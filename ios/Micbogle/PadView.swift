import UIKit

/// Draws a Game Boy Advance's buttons and tells which of them the fingers are on.
final class PadView: UIView {
    /// A round or pill-shaped button.
    private struct Button {
        let bit: PadButtons
        let label: String
        let textSize: CGFloat
        var area = CGRect.zero

        /// Whether a finger here presses it. That reaches a bit beyond its edge.
        func touched(_ point: CGPoint, reach: CGFloat) -> Bool {
            let radius = area.height / 2
            let nearest = max(area.minX + radius, min(area.maxX - radius, point.x))
            return hypot(point.x - nearest, point.y - area.midY) <= radius + reach
        }
    }

    private static let buttonColor = UIColor(red: 0.18, green: 0.23, blue: 0.22, alpha: 1)
    private static let heldColor = UIColor(red: 0.50, green: 0.84, blue: 0.75, alpha: 1)
    private static let labelColor = UIColor(red: 0.89, green: 0.94, blue: 0.92, alpha: 1)
    private static let heldLabelColor = UIColor(red: 0, green: 0.22, blue: 0.17, alpha: 1)

    var onButtons: ((PadButtons) -> Void)?

    private var buttons = [
        Button(bit: .a, label: "A", textSize: 1.1),
        Button(bit: .b, label: "B", textSize: 1.1),
        Button(bit: .l, label: "L", textSize: 0.8),
        Button(bit: .r, label: "R", textSize: 0.8),
        Button(bit: .select, label: "SELECT", textSize: 0.5),
        Button(bit: .start, label: "START", textSize: 0.5),
    ]
    private var unit: CGFloat = 0 // everything is in proportion to this
    private var cross = CGPoint.zero
    private var crossRadius: CGFloat = 0
    private var held: PadButtons = []
    private let feedback = UIImpactFeedbackGenerator(style: .light)

    override init(frame: CGRect) {
        super.init(frame: frame)
        backgroundColor = .clear
        contentMode = .redraw
        isMultipleTouchEnabled = true
        isAccessibilityElement = true
        accessibilityLabel = "Game Boy Advance buttons"
        accessibilityTraits = .allowsDirectInteraction
    }

    required init?(coder: NSCoder) { fatalError("not used") }

    func releaseAll() { hold([]) }

    override func layoutSubviews() {
        super.layoutSubviews()
        let w = bounds.width, h = bounds.height
        // Thumb-sized on a phone, and no bigger than that on an iPad. In portrait,
        // which only iPads have, it all sits at the bottom.
        unit = min(w / 20, h / 10, 40)
        let middle = h - unit * 4.2
        crossRadius = unit * 2.7
        cross = CGPoint(x: unit * 3.9, y: middle)
        func area(_ x: CGFloat, _ y: CGFloat, _ width: CGFloat, _ height: CGFloat) -> CGRect {
            CGRect(x: x - unit * width / 2, y: y - unit * height / 2, width: unit * width, height: unit * height)
        }
        buttons[0].area = area(w - unit * 2.5, middle - unit * 0.9, 2.7, 2.7)
        buttons[1].area = area(w - unit * 5.8, middle + unit * 0.9, 2.7, 2.7)
        buttons[2].area = area(unit * 3.2, middle - unit * 4.5, 4.8, 1.5)
        buttons[3].area = area(w - unit * 3.2, middle - unit * 4.5, 4.8, 1.5)
        buttons[4].area = area(w / 2 - unit * 1.6, h - unit * 1.4, 2.6, 1)
        buttons[5].area = area(w / 2 + unit * 1.6, h - unit * 1.4, 2.6, 1)
        setNeedsDisplay()
    }

    override func draw(_ rect: CGRect) {
        drawCross()
        for button in buttons {
            let down = held.contains(button.bit)
            (down ? Self.heldColor : Self.buttonColor).setFill()
            UIBezierPath(roundedRect: button.area, cornerRadius: button.area.height / 2).fill()
            let label = NSAttributedString(string: button.label, attributes: [
                .font: UIFont.systemFont(ofSize: unit * button.textSize),
                .foregroundColor: down ? Self.heldLabelColor : Self.labelColor,
            ])
            let size = label.size()
            label.draw(at: CGPoint(x: button.area.midX - size.width / 2, y: button.area.midY - size.height / 2))
        }
    }

    private func drawCross() {
        let half = crossRadius / 3
        func fill(_ x: ClosedRange<CGFloat>, _ y: ClosedRange<CGFloat>) {
            UIBezierPath(roundedRect: CGRect(
                x: cross.x + x.lowerBound, y: cross.y + y.lowerBound,
                width: x.upperBound - x.lowerBound, height: y.upperBound - y.lowerBound
            ), cornerRadius: unit * 0.25).fill()
        }
        let along = -crossRadius...crossRadius, across = -half...half
        let before = -crossRadius...(-half), after = half...crossRadius
        Self.buttonColor.setFill()
        fill(along, across)
        fill(across, along)
        Self.heldColor.setFill()
        if held.contains(.left) { fill(before, across) }
        if held.contains(.right) { fill(after, across) }
        if held.contains(.up) { fill(across, before) }
        if held.contains(.down) { fill(across, after) }
    }

    override func touchesBegan(_ touches: Set<UITouch>, with event: UIEvent?) { update(event) }
    override func touchesMoved(_ touches: Set<UITouch>, with event: UIEvent?) { update(event) }
    override func touchesEnded(_ touches: Set<UITouch>, with event: UIEvent?) { update(event) }
    override func touchesCancelled(_ touches: Set<UITouch>, with event: UIEvent?) { update(event) }

    /// Works it out afresh from all fingers each time, so they can slide between buttons.
    private func update(_ event: UIEvent?) {
        var now: PadButtons = []
        for touch in event?.touches(for: self) ?? [] where touch.phase != .ended && touch.phase != .cancelled {
            now.formUnion(at(touch.location(in: self)))
        }
        hold(now)
    }

    /// The buttons a finger here presses: between A and B it is both, as with a real thumb.
    private func at(_ point: CGPoint) -> PadButtons {
        let found = buttons.filter { $0.touched(point, reach: unit * 0.6) }
        return found.isEmpty ? direction(point.x - cross.x, point.y - cross.y) : PadButtons(found.map(\.bit))
    }

    /// Eight directions, each an equal slice around the middle of the cross.
    private func direction(_ dx: CGFloat, _ dy: CGFloat) -> PadButtons {
        let distance = hypot(dx, dy)
        if distance < crossRadius * 0.2 || distance > crossRadius * 1.5 { return [] }
        let diagonal = distance * sin(.pi / 8)
        var found: PadButtons = []
        if dx < -diagonal { found.insert(.left) }
        if dx > diagonal { found.insert(.right) }
        if dy < -diagonal { found.insert(.up) }
        if dy > diagonal { found.insert(.down) }
        return found
    }

    private func hold(_ now: PadButtons) {
        if now == held { return }
        if !now.subtracting(held).isEmpty { feedback.impactOccurred() }
        held = now
        setNeedsDisplay()
        onButtons?(now)
    }
}
