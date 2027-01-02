import SwiftUI

// The logo: TowerShape (TowerShape.swift, which the widgets share) on its tile.
struct LogoMark: View {
    var size: CGFloat = 56

    var body: some View {
        ZStack {
            RoundedRectangle(cornerRadius: size / 4, style: .continuous)
                .fill(Theme.markBackground)
                .strokeBorder(.separator, lineWidth: 1)
            TowerShape()
                .fill(Theme.markForeground)
        }
        .frame(width: size, height: size)
        .accessibilityHidden(true)
    }
}
