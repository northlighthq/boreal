import Foundation
import WindgateCore

struct CoreError: LocalizedError, Sendable {
    let message: String

    var errorDescription: String? { message }
}

private struct Reply<Value: Decodable>: Decodable {
    let result: Value?
    let error: String?
}

private struct Nothing: Codable {}

private final class EventSink: @unchecked Sendable {
    static let shared = EventSink()

    private let lock = NSLock()
    private var handler: (@Sendable (CoreEvent) -> Void)?

    func use(_ handler: @escaping @Sendable (CoreEvent) -> Void) {
        lock.withLock { self.handler = handler }
    }

    func receive(_ text: UnsafePointer<CChar>) {
        guard let event = try? Core.decoder().decode(CoreEvent.self, from: Data(String(cString: text).utf8)) else { return }
        lock.withLock { handler }?(event)
    }
}

enum Core {
    static func start(_ handler: @escaping @Sendable (CoreEvent) -> Void) {
        EventSink.shared.use(handler)
        WindgateStart { text in
            guard let text else { return }
            EventSink.shared.receive(text)
        }
    }

    static func call(_ method: String) throws {
        _ = try send(method, Nothing(), returning: Nothing.self)
    }

    static func call(_ method: String, _ input: some Encodable) throws {
        _ = try send(method, input, returning: Nothing.self)
    }

    static func get<Value: Decodable>(_ method: String, returning type: Value.Type = Value.self) throws -> Value {
        try get(method, Nothing(), returning: type)
    }

    static func get<Value: Decodable>(_ method: String, _ input: some Encodable, returning type: Value.Type = Value.self) throws -> Value {
        guard let value = try send(method, input, returning: type) else {
            throw CoreError(message: "Windgate didn't get an answer.")
        }

        return value
    }

    static func find<Value: Decodable>(_ method: String, _ input: some Encodable, returning type: Value.Type = Value.self) throws -> Value? {
        try send(method, input, returning: type)
    }

    static func frame(session id: String, offset: Int) -> Frame? {
        var size: Int32 = 0

        guard let bytes = id.withMutableCString({ WindgateFrame($0, Int32(clamping: offset), &size) }) else { return nil }

        return Frame(Data(bytesNoCopy: bytes, count: Int(size), deallocator: .custom { pointer, _ in WindgateFree(pointer) }))
    }

    static func preview(session id: String) -> Frame? {
        var size: Int32 = 0

        guard let bytes = id.withMutableCString({ WindgatePreview($0, &size) }) else { return nil }

        return Frame(Data(bytesNoCopy: bytes, count: Int(size), deallocator: .custom { pointer, _ in WindgateFree(pointer) }))
    }

    static func decoder() -> JSONDecoder {
        let decoder = JSONDecoder()
        decoder.dateDecodingStrategy = .custom { decoder in
            let text = try decoder.singleValueContainer().decode(String.self)
            return try date(text)
        }
        return decoder
    }

    private static func date(_ text: String) throws -> Date {
        let whole = text.replacingOccurrences(of: "\\.\\d+", with: "", options: .regularExpression)
        return try Date(whole, strategy: .iso8601)
    }

    private static func send<Value: Decodable>(_ method: String, _ input: some Encodable, returning type: Value.Type) throws -> Value? {
        let text = String(decoding: try JSONEncoder().encode(input), as: UTF8.self)
        let answer = method.withMutableCString { method in
            text.withMutableCString { WindgateCall(method, $0) }
        }

        guard let answer else { throw CoreError(message: "Windgate didn't get an answer.") }
        defer { WindgateFree(answer) }

        let reply = try decoder().decode(Reply<Value>.self, from: Data(String(cString: answer).utf8))

        if let message = reply.error {
            throw CoreError(message: message)
        }

        return reply.result
    }
}

private extension String {
    func withMutableCString<Result>(_ body: (UnsafeMutablePointer<CChar>) throws -> Result) rethrows -> Result {
        var bytes = Array(utf8CString)
        return try bytes.withUnsafeMutableBufferPointer { try body($0.baseAddress!) }
    }
}
