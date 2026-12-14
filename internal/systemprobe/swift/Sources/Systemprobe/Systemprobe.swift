import Foundation
import Darwin
import IOKit.ps
import SystemConfiguration

func makeTelemetry() throws -> any Telemetry { NativeTelemetry() }

final class NativeTelemetry: Telemetry {
    private var networkAt = Date.distantPast
    private var addresses: [NetworkAddress] = []
    private var dns: [String] = []
    private lazy var bootDate: Date? = {
        var value = timeval()
        var size = MemoryLayout<timeval>.size
        guard sysctlbyname("kern.boottime", &value, &size, nil, 0) == 0 else { return nil }
        return Date(timeIntervalSince1970: Double(value.tv_sec) + Double(value.tv_usec) / 1_000_000)
    }()

    func read(metrics: [String]) async throws -> Snapshot {
        try Task.checkCancellation()
        let selected = Set(metrics)
        var warnings: [String] = []
        let host = mach_host_self()
        defer { mach_port_deallocate(mach_task_self_, host) }

        var cpu = host_cpu_load_info_data_t()
        var cpuOK = false
        if selected.contains("cpu") {
            var count = mach_msg_type_number_t(MemoryLayout<host_cpu_load_info_data_t>.size / MemoryLayout<integer_t>.size)
            cpuOK = withUnsafeMutablePointer(to: &cpu) { pointer in
                pointer.withMemoryRebound(to: integer_t.self, capacity: Int(count)) {
                    host_statistics(host, HOST_CPU_LOAD_INFO, $0, &count) == KERN_SUCCESS
                }
            }
            if !cpuOK { warnings.append("CPU 信息暂不可用") }
        }

        var memoryTotal: UInt64 = 0
        var memoryUsed: UInt64 = 0
        var memoryOK = false
        if selected.contains("memory") {
            var memory = vm_statistics64_data_t()
            var count = mach_msg_type_number_t(MemoryLayout<vm_statistics64_data_t>.size / MemoryLayout<integer_t>.size)
            let statsOK = withUnsafeMutablePointer(to: &memory) { pointer in
                pointer.withMemoryRebound(to: integer_t.self, capacity: Int(count)) {
                    host_statistics64(host, HOST_VM_INFO64, $0, &count) == KERN_SUCCESS
                }
            }
            var pageSize: vm_size_t = 0
            memoryOK = statsOK && host_page_size(host, &pageSize) == KERN_SUCCESS
            memoryTotal = ProcessInfo.processInfo.physicalMemory
            let usedPages = UInt64(memory.active_count) + UInt64(memory.wire_count) + UInt64(memory.compressor_page_count)
            memoryUsed = min(memoryTotal, usedPages * UInt64(pageSize))
            if !memoryOK { warnings.append("内存信息暂不可用") }
        }

        var diskTotal: UInt64 = 0
        var diskFree: UInt64 = 0
        if selected.contains("disk") {
            let disk = try? FileManager.default.attributesOfFileSystem(forPath: NSHomeDirectory())
            diskTotal = (disk?[.systemSize] as? NSNumber)?.uint64Value ?? 0
            diskFree = (disk?[.systemFreeSize] as? NSNumber)?.uint64Value ?? 0
            if diskTotal == 0 { warnings.append("磁盘信息暂不可用") }
        }
        let network = selected.contains("network") ? readInterfaces() : (values: [InterfaceCounters](), available: false)
        if selected.contains("network") && !network.available { warnings.append("网络信息暂不可用") }
        if selected.contains("info") && Date().timeIntervalSince(networkAt) >= 5 {
            addresses = readAddresses()
            dns = readDNS()
            networkAt = Date()
        }
        let battery = selected.contains("battery") ? readBattery() : (present: false, percent: 0.0, charging: false)
        var thermal = "unknown"
        if selected.contains("thermal") {
            switch ProcessInfo.processInfo.thermalState {
            case .nominal: thermal = "nominal"
            case .fair: thermal = "fair"
            case .serious: thermal = "serious"
            case .critical: thermal = "critical"
            @unknown default: thermal = "unknown"
            }
        }
        let uptime = selected.contains("info") ? (bootDate.map { max(0, Date().timeIntervalSince($0)) } ?? ProcessInfo.processInfo.systemUptime) : 0
        try Task.checkCancellation()
        return Snapshot(
            cpuUser: UInt64(cpu.cpu_ticks.0), cpuSystem: UInt64(cpu.cpu_ticks.1),
            cpuIdle: UInt64(cpu.cpu_ticks.2), cpuNice: UInt64(cpu.cpu_ticks.3), cpuAvailable: cpuOK,
            memoryTotal: memoryTotal, memoryUsed: memoryUsed, memoryAvailable: memoryOK,
            diskTotal: diskTotal, diskFree: diskFree, diskAvailable: diskTotal > 0,
            interfaces: network.values, networkAvailable: network.available,
            addresses: selected.contains("info") ? addresses : [], dnsServers: selected.contains("info") ? dns : [],
            uptimeSeconds: uptime,
            batteryPresent: battery.present, batteryPercent: battery.percent, batteryCharging: battery.charging,
            thermalState: thermal, warnings: warnings)
    }

    private func readAddresses() -> [NetworkAddress] {
        var first: UnsafeMutablePointer<ifaddrs>?
        guard getifaddrs(&first) == 0, let first else { return [] }
        defer { freeifaddrs(first) }
        var result: [NetworkAddress] = []
        var cursor: UnsafeMutablePointer<ifaddrs>? = first
        while let pointer = cursor {
            let value = pointer.pointee
            cursor = value.ifa_next
            guard value.ifa_flags & UInt32(IFF_UP) != 0,
                  value.ifa_flags & UInt32(IFF_LOOPBACK) == 0, let address = value.ifa_addr else { continue }
            let name = String(cString: value.ifa_name)
            guard name.hasPrefix("en") || name.hasPrefix("utun") || name.hasPrefix("bridge") else { continue }
            let family = Int32(address.pointee.sa_family)
            guard family == AF_INET || family == AF_INET6 else { continue }
            var host = [CChar](repeating: 0, count: Int(NI_MAXHOST))
            guard getnameinfo(address, socklen_t(address.pointee.sa_len), &host, socklen_t(host.count),
                              nil, 0, NI_NUMERICHOST) == 0 else { continue }
            let ip = String(cString: host)
            // Link-local IPv6 is not a useful address for accessing a development server.
            guard !ip.lowercased().hasPrefix("fe80:") else { continue }
            result.append(NetworkAddress(interface: name, address: ip))
        }
        return result.sorted {
            let left = $0.interface.hasPrefix("en"), right = $1.interface.hasPrefix("en")
            if left != right { return left }
            if $0.interface != $1.interface { return $0.interface < $1.interface }
            return $0.address < $1.address
        }
    }

    private func readDNS() -> [String] {
        guard let store = SCDynamicStoreCreate(nil, "Envhome.Network" as CFString, nil, nil) else { return [] }
        var keys = ["State:/Network/Global/DNS"]
        if let services = SCDynamicStoreCopyKeyList(store, "State:/Network/Service/.*/DNS" as CFString) as? [String] {
            keys.append(contentsOf: services.sorted())
        }
        var result: [String] = []
        for key in keys {
            guard let values = SCDynamicStoreCopyValue(store, key as CFString) as? [String: Any],
                  let servers = values["ServerAddresses"] as? [String] else { continue }
            for server in servers where !result.contains(server) { result.append(server) }
        }
        return result
    }

    private func readBattery() -> (present: Bool, percent: Double, charging: Bool) {
        guard let info = IOPSCopyPowerSourcesInfo()?.takeRetainedValue(),
              let list = IOPSCopyPowerSourcesList(info)?.takeRetainedValue() as? [CFTypeRef] else {
            return (false, 0, false)
        }
        for source in list {
            guard let values = IOPSGetPowerSourceDescription(info, source)?.takeUnretainedValue() as? [String: Any],
                  values[kIOPSTypeKey] as? String == kIOPSInternalBatteryType,
                  let current = values[kIOPSCurrentCapacityKey] as? NSNumber,
                  let maximum = values[kIOPSMaxCapacityKey] as? NSNumber, maximum.doubleValue > 0 else { continue }
            return (true, min(100, max(0, current.doubleValue / maximum.doubleValue * 100)),
                    (values[kIOPSIsChargingKey] as? NSNumber)?.boolValue ?? false)
        }
        return (false, 0, false)
    }

    private func readInterfaces() -> (values: [InterfaceCounters], available: Bool) {
        var mib: [Int32] = [CTL_NET, PF_ROUTE, 0, 0, NET_RT_IFLIST2, 0]
        var size = 0
        guard sysctl(&mib, 6, nil, &size, nil, 0) == 0, size <= 2 * 1024 * 1024 else { return ([], false) }
        var buffer = [UInt8](repeating: 0, count: size)
        let ok = buffer.withUnsafeMutableBytes { sysctl(&mib, 6, $0.baseAddress, &size, nil, 0) == 0 }
        guard ok else { return ([], false) }
        var values: [InterfaceCounters] = []
        buffer.withUnsafeBytes { bytes in
            var offset = 0
            while offset + MemoryLayout<if_msghdr2>.size <= size {
                let header = bytes.loadUnaligned(fromByteOffset: offset, as: if_msghdr2.self)
                let length = Int(header.ifm_msglen)
                guard length > 0, offset + length <= size else { break }
                defer { offset += length }
                guard header.ifm_type == RTM_IFINFO2, header.ifm_flags & IFF_UP != 0,
                      header.ifm_flags & IFF_LOOPBACK == 0 else { continue }
                var nameBuffer = [CChar](repeating: 0, count: Int(IF_NAMESIZE))
                guard if_indextoname(UInt32(header.ifm_index), &nameBuffer) != nil else { continue }
                let name = String(cString: nameBuffer)
                // Physical Ethernet/Wi-Fi counters; omit virtual VPN/bridge interfaces to avoid counting traffic twice.
                guard name.hasPrefix("en") else { continue }
                values.append(InterfaceCounters(name: name, received: header.ifm_data.ifi_ibytes, sent: header.ifm_data.ifi_obytes))
            }
        }
        return (values, true)
    }
}
