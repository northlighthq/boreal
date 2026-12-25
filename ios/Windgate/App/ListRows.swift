import SwiftUI

struct ListTitle: View {
    private let title: LocalizedStringKey

    init(_ title: LocalizedStringKey) {
        self.title = title
    }

    var body: some View {
        Text(title)
            .font(.title2.bold())
            .padding(.top, 20)
            .listRowSeparator(.hidden)
            .accessibilityAddTraits(.isHeader)
    }
}

struct ListNote: View {
    let text: String
    var failed = false

    var body: some View {
        Text(text)
            .font(.footnote)
            .foregroundStyle(failed ? AnyShapeStyle(.red) : AnyShapeStyle(.secondary))
            .listRowSeparator(.hidden)
    }
}
