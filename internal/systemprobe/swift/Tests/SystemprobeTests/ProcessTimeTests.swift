import Darwin
import Foundation
import XCTest
@testable import Systemprobe

final class ProcessTimeTests: XCTestCase {
    func testTimebaseKeepsLongRunningProcessesWithoutMultiplicationOverflow() {
        XCTAssertEqual(processTimeNanoseconds(24_000_000, numer: 125, denom: 3), 1_000_000_000)
        XCTAssertEqual(processTimeNanoseconds(3_000_000_000, numer: 1, denom: 1), 3_000_000_000)
        XCTAssertEqual(processTimeNanoseconds(1_000_000_000_000_000_000, numer: 3, denom: 3), 1_000_000_000_000_000_000)
    }

    func testNativeProcessCPUAgreesWithGetrusage() async throws {
        let collector = EnergyCollector()
        let before = try await collector.readProcesses().processes.first { $0.pid == Int(getpid()) }
        var first = rusage()
        XCTAssertEqual(getrusage(RUSAGE_SELF, &first), 0)
        let start = ProcessInfo.processInfo.systemUptime
        var iterations = 0
        while ProcessInfo.processInfo.systemUptime - start < 0.5 { iterations &+= 1 }
        var last = rusage()
        XCTAssertEqual(getrusage(RUSAGE_SELF, &last), 0)
        let after = try await collector.readProcesses().processes.first { $0.pid == Int(getpid()) }
        let measured = try XCTUnwrap(after).cpuTime - XCTUnwrap(before).cpuTime
        let seconds: (rusage) -> Double = { value in
            Double(value.ru_utime.tv_sec + value.ru_stime.tv_sec) + Double(value.ru_utime.tv_usec + value.ru_stime.tv_usec) / 1_000_000
        }
        let independent = (seconds(last) - seconds(first)) * 1_000_000_000
        XCTAssertGreaterThan(iterations, 0)
        XCTAssertGreaterThan(independent, 0)
        XCTAssertEqual(Double(measured) / independent, 1, accuracy: 0.15)
    }
}
