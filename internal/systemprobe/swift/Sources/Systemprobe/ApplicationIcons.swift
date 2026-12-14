import AppKit
import Foundation

func makeApplicationIcons() throws -> any ApplicationIcons { LocalApplicationIcons() }

final class LocalApplicationIcons: ApplicationIcons {
    private var installed: [String: Set<String>]?

    func read(path: String, name: String) async throws -> Data {
        try Task.checkCancellation()
        let fileManager = FileManager.default
        var appPath: String?
        if path.hasPrefix("/"), let range = path.range(of: ".app") {
            let normalized = String(path[..<range.upperBound])
            if fileManager.fileExists(atPath: normalized) { appPath = normalized }
        }
        if appPath == nil {
            let key = name.lowercased()
            var matches = Set<String>()
            for app in NSWorkspace.shared.runningApplications {
                guard let url = app.bundleURL else { continue }
                let title = url.deletingPathExtension().lastPathComponent.lowercased()
                if title == key || app.localizedName?.lowercased() == key { matches.insert(url.path) }
            }
            if matches.isEmpty {
                if installed == nil { installed = applicationIndex() }
                matches = installed?[key] ?? []
            }
            if matches.count == 1 { appPath = matches.first }
        }
        guard let appPath else { return Data() }
        try Task.checkCancellation()
        let icon = NSWorkspace.shared.icon(forFile: appPath)
        var proposed = CGRect(x: 0, y: 0, width: 64, height: 64)
        guard let source = icon.cgImage(forProposedRect: &proposed, context: nil, hints: nil),
              let context = CGContext(data: nil, width: 64, height: 64, bitsPerComponent: 8,
                                      bytesPerRow: 0, space: CGColorSpaceCreateDeviceRGB(),
                                      bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue) else { return Data() }
        context.interpolationQuality = .high
        context.draw(source, in: CGRect(x: 0, y: 0, width: 64, height: 64))
        guard let image = context.makeImage(),
              let data = NSBitmapImageRep(cgImage: image).representation(using: .png, properties: [:]) else { return Data() }
        return data
    }

    private func applicationIndex() -> [String: Set<String>] {
        let fm = FileManager.default
        let directories = ["/Applications", "/Applications/Utilities", "/System/Applications", "/System/Applications/Utilities", fm.homeDirectoryForCurrentUser.appendingPathComponent("Applications").path]
        var index: [String: Set<String>] = [:]
        for directory in directories {
            guard let urls = try? fm.contentsOfDirectory(at: URL(fileURLWithPath: directory), includingPropertiesForKeys: nil, options: .skipsHiddenFiles) else { continue }
            for url in urls where url.pathExtension == "app" {
                var names = [url.deletingPathExtension().lastPathComponent]
                if let bundle = Bundle(url: url) {
                    for key in ["CFBundleDisplayName", "CFBundleName"] {
                        if let value = bundle.object(forInfoDictionaryKey: key) as? String { names.append(value) }
                    }
                }
                for name in names { index[name.lowercased(), default: []].insert(url.path) }
            }
        }
        return index
    }
}
