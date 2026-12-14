import Foundation
func makeStartupFiles() throws -> any StartupFiles { LaunchFileReader() }
final class LaunchFileReader: StartupFiles {
 func read(directories: [String]) async throws -> [LaunchFile] {
  var out: [LaunchFile] = []
  for directory in directories {
   for name in (try? FileManager.default.contentsOfDirectory(atPath: directory)) ?? [] where name.hasSuffix(".plist") {
    try Task.checkCancellation()
    let path = (directory as NSString).appendingPathComponent(name)
    guard let data = try? Data(contentsOf: URL(fileURLWithPath: path)), data.count < 2_097_152,
      let plist = (try? PropertyListSerialization.propertyList(from: data, format: nil)) as? [String: Any], let label = plist["Label"] as? String else {
      out.append(LaunchFile(path: path, label: name, executable: "", appName: "", disabled: false, valid: false, runAtLoad: false, keepAlive: false)); continue
    }
    let executable = (plist["Program"] as? String) ?? (plist["ProgramArguments"] as? [String])?.first ?? ""
    var appName = ""
    if let range = executable.range(of: ".app/Contents/") {
      let appPath = String(executable[..<range.lowerBound]) + ".app"
      let bundle = Bundle(path: appPath)
      appName = (bundle?.object(forInfoDictionaryKey: "CFBundleDisplayName") as? String) ?? (bundle?.object(forInfoDictionaryKey: "CFBundleName") as? String) ?? URL(fileURLWithPath: appPath).deletingPathExtension().lastPathComponent
    }
    let keepAlive = (plist["KeepAlive"] as? Bool ?? false) || plist["KeepAlive"] is [String: Any]
    out.append(LaunchFile(path: path, label: label, executable: executable, appName: appName, disabled: plist["Disabled"] as? Bool ?? false, valid: true, runAtLoad: plist["RunAtLoad"] as? Bool ?? false, keepAlive: keepAlive))
   }
  }
  return out
 }
}
