@preconcurrency import CoreServices
import Foundation

func makeLoginApps() throws -> any LoginApps { LoginAppReader() }

final class LoginAppReader: LoginApps {
    func read() async throws -> [LoginApp] {
        try Task.checkCancellation()
        guard let list = LSSharedFileListCreate(kCFAllocatorDefault,
            kLSSharedFileListSessionLoginItems.takeUnretainedValue(), nil)?.takeRetainedValue() else {
            throw unavailable()
        }
        var seed: UInt32 = 0
        guard let entries = LSSharedFileListCopySnapshot(list, &seed)?.takeRetainedValue()
            as? [LSSharedFileListItem] else { throw unavailable() }

        // Browsing must neither mount network volumes nor open an authorization dialog.
        let flags = UInt32(kLSSharedFileListNoUserInteraction | kLSSharedFileListDoNotMountVolumes)
        var result: [LoginApp] = []
        var seen = Set<String>()
        for entry in entries {
            try Task.checkCancellation()
            guard let url = LSSharedFileListItemCopyResolvedURL(entry, flags, nil)?.takeRetainedValue()
                as URL?, url.isFileURL, seen.insert(url.path).inserted else { continue }
            let name = LSSharedFileListItemCopyDisplayName(entry).takeRetainedValue() as String
            result.append(LoginApp(name: name.isEmpty ? url.deletingPathExtension().lastPathComponent : name, path: url.path))
        }
        return result
    }

    private func unavailable() -> NSError {
        NSError(domain: "Envhome.Startup", code: 1,
            userInfo: [NSLocalizedDescriptionKey: "登录应用暂不可读，可在系统设置中查看"])
    }
}
