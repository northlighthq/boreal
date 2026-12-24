import SwiftUI

struct Mark: Shape {
    nonisolated static let aspectRatio: CGFloat = 810 / 378

    nonisolated private static let size = CGSize(width: 810, height: 378)
    nonisolated private static let step: CGFloat = 330

    func path(in rect: CGRect) -> Path {
        var path = Path()
        path.addPath(Self.wave)
        path.addPath(Self.wave, transform: CGAffineTransform(translationX: Self.step, y: 0))
        path.addRoundedRect(in: CGRect(x: 660, y: 0, width: 150, height: 189), cornerSize: CGSize(width: 36, height: 36))

        let scale = min(rect.width / Self.size.width, rect.height / Self.size.height)
        return path.applying(CGAffineTransform(scaleX: scale, y: scale).concatenating(CGAffineTransform(translationX: rect.minX, y: rect.minY)))
    }

    nonisolated private static var wave: Path {
        var path = Path()
        path.move(to: CGPoint(x: 0, y: 0))
        path.addCurve(to: CGPoint(x: 113.2, y: 52.9), control1: CGPoint(x: 40, y: 0), control2: CGPoint(x: 77.7, y: 17.6))
        path.addLine(to: CGPoint(x: 196.8, y: 136.1))
        path.addCurve(to: CGPoint(x: 310, y: 189), control1: CGPoint(x: 232.3, y: 171.4), control2: CGPoint(x: 275, y: 189))
        path.addLine(to: CGPoint(x: 310, y: 378))
        path.addCurve(to: CGPoint(x: 196.8, y: 325.1), control1: CGPoint(x: 275, y: 378), control2: CGPoint(x: 232.3, y: 360.4))
        path.addLine(to: CGPoint(x: 113.2, y: 241.9))
        path.addCurve(to: CGPoint(x: 0, y: 189), control1: CGPoint(x: 77.7, y: 206.6), control2: CGPoint(x: 40, y: 189))
        path.closeSubpath()
        return path
    }
}
