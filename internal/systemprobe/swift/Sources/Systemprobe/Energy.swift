import Foundation
import Darwin
import IOKit
import Security
import OSLog

func makeProcessTelemetry() throws -> any ProcessTelemetry { ProcessCollector() }

final class ProcessCollector: ProcessTelemetry {
    private let collector = EnergyCollector()
    func read() async throws -> ProcessSnapshot { try await collector.readProcesses() }
}

func makeEnergyTelemetry() throws -> any EnergyTelemetry { EnergyCollector() }
func makeSecrets() throws -> any Secrets { KeychainSecrets() }

final class EnergyCollector: EnergyTelemetry {
	private let timebase: mach_timebase_info_data_t = {
		var value = mach_timebase_info_data_t()
		if mach_timebase_info(&value) != KERN_SUCCESS || value.denom == 0 {
			value.numer = 1
			value.denom = 1
		}
		return value
	}()
    private var names: [String: String] = [:]
    private struct Identity {
        let start: UInt64
        let executable: UUID
        let path: String
        let appPath: String
        let name: String
    }
    private var identities: [Int32: Identity] = [:]
    func read() async throws -> EnergySnapshot {
        let sample = try await readProcesses()
        let power = readPower()
        let warnings = sample.processes.isEmpty ? ["当前系统无法读取软件能耗计数"] : []
        return EnergySnapshot(processes: sample.processes, powerWatts: power.watts, powerAvailable: power.available,
            externalPower: power.external, powerSource: power.source, readable: sample.processes.count,
            unreadable: sample.unreadable, warnings: warnings)
    }
    func readProcesses() async throws -> ProcessSnapshot {
        try Task.checkCancellation()
        let capacity = min(32768, max(4096, Int(proc_listallpids(nil, 0)) + 256))
        var pids = [Int32](repeating: 0, count: capacity)
        let count = pids.withUnsafeMutableBytes { proc_listallpids($0.baseAddress, Int32($0.count)) }
        var processes: [ProcessCounters] = []
        var next: [Int32: Identity] = [:]
        var unreadable = 0
        for pid in pids.prefix(max(0, min(Int(count), pids.count))) where pid > 0 {
            try Task.checkCancellation()
            var usage = rusage_info_v6()
            let result = withUnsafeMutablePointer(to: &usage) { pointer in
                pointer.withMemoryRebound(to: rusage_info_t?.self, capacity: 1) { proc_pid_rusage(pid, RUSAGE_INFO_V6, $0) }
            }
            if result != 0 { unreadable += 1; continue }
            let executable = UUID(uuid: usage.ri_uuid)
            let identity: Identity
            if let cached = identities[pid], cached.start == usage.ri_proc_start_abstime,
               cached.executable == executable {
                identity = cached
            } else {
                var buffer = [CChar](repeating: 0, count: 4096)
                guard proc_pidpath(pid, &buffer, UInt32(buffer.count)) > 0 else { unreadable += 1; continue }
                let path = String(cString: buffer)
                let appPath: String
                if let range = path.range(of: ".app/Contents/") { appPath = String(path[..<range.lowerBound]) + ".app" }
                else { appPath = path }
                var name = names[appPath]
                if name == nil {
                    let bundle = appPath.hasSuffix(".app") ? Bundle(path: appPath) : nil
                    name = (bundle?.object(forInfoDictionaryKey: "CFBundleDisplayName") as? String)
                        ?? (bundle?.object(forInfoDictionaryKey: "CFBundleName") as? String)
                        ?? URL(fileURLWithPath: appPath).deletingPathExtension().lastPathComponent
                    if names.count > 2048 { names.removeAll() }
                    names[appPath] = name
                }
                identity = Identity(start: usage.ri_proc_start_abstime, executable: executable,
                                    path: path, appPath: appPath, name: name ?? appPath)
            }
            next[pid] = identity
            processes.append(ProcessCounters(pid: Int(pid), start: usage.ri_proc_start_abstime, id: identity.appPath,
                name: identity.name, path: identity.path,
                cpuTime: processTimeNanoseconds(usage.ri_user_time + usage.ri_system_time, numer: timebase.numer, denom: timebase.denom),
                energyNJ: usage.ri_energy_nj, memory: usage.ri_phys_footprint,
                wakeups: usage.ri_interrupt_wkups, energyAvailable: usage.ri_energy_nj > 0))
        }
        identities = next
        try Task.checkCancellation()
        return ProcessSnapshot(processes: processes, unreadable: unreadable)
    }

    private func readPower() -> (watts: Double, available: Bool, external: Bool, source: String) {
        let entry = IOServiceGetMatchingService(kIOMainPortDefault, IOServiceMatching("AppleSmartBattery"))
        guard entry != 0 else { return (0, false, false, "这台机器没有电池侧功率读数") }
        defer { IOObjectRelease(entry) }
        var properties: Unmanaged<CFMutableDictionary>?
        guard IORegistryEntryCreateCFProperties(entry, &properties, kCFAllocatorDefault, 0) == KERN_SUCCESS,
              let values = properties?.takeRetainedValue() as? [String: Any] else {
            return (0, false, false, "电池功率暂不可用")
        }
        let external = (values["ExternalConnected"] as? NSNumber)?.boolValue ?? false
        // SystemLoad is macOS power telemetry in milliwatts. It measures load,
        // unlike SystemPowerIn, which also includes charging on an adapter.
        if let telemetry = values["PowerTelemetryData"] as? [String: Any],
           let load = (telemetry["SystemLoad"] as? NSNumber)?.doubleValue, load > 0, load < 1_000_000 {
            return (load / 1000, true, external, "系统功率读数")
        }
        if !external,
           let voltage = (values["Voltage"] as? NSNumber)?.doubleValue,
           let current = ((values["InstantAmperage"] ?? values["Amperage"]) as? NSNumber)?.doubleValue,
           voltage > 0, current <= 0 {
            return (abs(current) * voltage / 1_000_000, true, false, "电池放电功率（估算）")
        }
        return (0, false, external, external ? "外接电源：此机型暂无整机功率读数" : "电池功率暂不可用")
    }
}

// proc_pid_rusage CPU times are Mach absolute ticks. The Go accumulators
// consume nanoseconds; Apple silicon's timebase is not necessarily 1:1.
func processTimeNanoseconds(_ ticks: UInt64, numer: UInt32, denom: UInt32) -> UInt64 {
    let numerator = UInt64(numer), denominator = UInt64(denom)
    return ticks / denominator * numerator + ticks % denominator * numerator / denominator
}

final class KeychainSecrets: Secrets {
    private let logger = Logger(subsystem: "dev.envhome.desktop", category: "keychain")
    private func query(service: String, account: String) -> [String: Any] {
        [kSecClass as String: kSecClassGenericPassword, kSecAttrService as String: service, kSecAttrAccount as String: account]
    }
    func load(service: String, account: String) async throws -> String {
        try Task.checkCancellation()
        var q = query(service: service, account: account)
        q[kSecReturnData as String] = true
        q[kSecMatchLimit as String] = kSecMatchLimitOne
        // This is the query policy; legacy file-keychain ACL checks can still prompt.
        q[kSecUseAuthenticationUI as String] = kSecUseAuthenticationUIFail
        logger.notice("Restoring connection credential service=\(service, privacy: .public)")
        var result: CFTypeRef?
        let status = SecItemCopyMatching(q as CFDictionary, &result)
        logger.notice("Restored connection credential service=\(service, privacy: .public) status=\(status)")
        if status == errSecItemNotFound { return "" }
        guard status == errSecSuccess, let data = result as? Data, let value = String(data: data, encoding: .utf8) else {
            throw NSError(domain: "Envhome.Keychain", code: Int(status), userInfo: [NSLocalizedDescriptionKey: "无法读取钥匙串凭据"])
        }
        return value
    }
    func save(service: String, account: String, value: String) async throws {
        try Task.checkCancellation()
        let q = query(service: service, account: account)
        let attributes: [String: Any] = [kSecValueData as String: Data(value.utf8)]
        logger.notice("Saving connection credential service=\(service, privacy: .public)")
        var status = SecItemUpdate(q as CFDictionary, attributes as CFDictionary)
        if status == errSecItemNotFound {
            var create = q
            create[kSecValueData as String] = Data(value.utf8)
            create[kSecAttrAccessible as String] = kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly
            status = SecItemAdd(create as CFDictionary, nil)
        }
        logger.notice("Saved connection credential service=\(service, privacy: .public) status=\(status)")
        guard status == errSecSuccess else { throw NSError(domain: "Envhome.Keychain", code: Int(status), userInfo: [NSLocalizedDescriptionKey: "无法保存钥匙串凭据"]) }
    }
    func delete(service: String, account: String) async throws {
        try Task.checkCancellation()
        logger.notice("Removing connection credential service=\(service, privacy: .public)")
        let status = SecItemDelete(query(service: service, account: account) as CFDictionary)
        logger.notice("Removed connection credential service=\(service, privacy: .public) status=\(status)")
        guard status == errSecSuccess || status == errSecItemNotFound else {
            throw NSError(domain: "Envhome.Keychain", code: Int(status), userInfo: [NSLocalizedDescriptionKey: "无法移除钥匙串凭据"])
        }
    }
}
