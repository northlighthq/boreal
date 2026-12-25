import SwiftUI

struct HostsView: View {
    private static let recentLimit = 3

    @Environment(AppStore.self) private var store
    @State private var editing: HostDraft?

    var body: some View {
        NavigationStack {
            List {
                if !recent.isEmpty {
                    Section("Recent") {
                        ForEach(recent) { host in
                            HostRow(host: host, recent: true, edit: { editing = HostDraft(host) })
                        }
                    }
                }

                ForEach(groups, id: \.name) { group in
                    Section(group.name) {
                        ForEach(group.hosts) { host in
                            HostRow(host: host, edit: { editing = HostDraft(host) })
                        }
                    }
                }
            }
            .overlay {
                if store.hosts.isEmpty { empty }
            }
            .navigationTitle("Hosts")
            .toolbar {
                ToolbarItem(placement: .topBarLeading) {
                    Mark()
                        .fill(Color.primary)
                        .aspectRatio(Mark.aspectRatio, contentMode: .fit)
                        .frame(width: 40)
                        .accessibilityHidden(true)
                }
                .sharedBackgroundVisibility(.hidden)

                ToolbarItem(placement: .topBarPinnedTrailing) {
                    Button("Add Host", systemImage: "plus") { editing = HostDraft() }
                }
            }
            .sheet(item: $editing) { draft in
                HostEditor(draft: draft)
            }
        }
    }

    private var empty: some View {
        ContentUnavailableView {
            VStack(spacing: 24) {
                Mark()
                    .fill(Color.primary)
                    .aspectRatio(Mark.aspectRatio, contentMode: .fit)
                    .frame(width: 112)
                    .accessibilityHidden(true)
                Text("Welcome to Windgate")
            }
        } description: {
            Text("Add your first server and connect to it with one tap.")
        } actions: {
            Button("Add Host") { editing = HostDraft() }
                .mainAction()
        }
    }

    private var recent: [Host] {
        guard store.hosts.count > Self.recentLimit else { return [] }

        return Array(store.hosts
            .filter { $0.lastUsed != nil }
            .sorted { ($0.lastUsed ?? .distantPast) > ($1.lastUsed ?? .distantPast) }
            .prefix(Self.recentLimit))
    }

    private var groups: [(name: String, hosts: [Host])] {
        let shown = Set(recent.map(\.id))

        return Dictionary(grouping: store.hosts.filter { !shown.contains($0.id) }, by: \.folder)
            .map { (name: $0.key, hosts: $0.value) }
            .sorted { $0.name.localizedStandardCompare($1.name) == .orderedAscending }
    }
}

struct HostRow: View {
    let host: Host
    var recent = false
    let edit: () -> Void

    @Environment(AppStore.self) private var store
    @State private var deleting = false

    var body: some View {
        Button { store.connect(host) } label: {
            HStack(spacing: 12) {
                HostBadge(initials: host.initials, filled: recent, connected: store.isConnected(host))

                VStack(alignment: .leading, spacing: 2) {
                    Text(host.title)
                        .foregroundStyle(Color.primary)
                    Text(host.detail)
                        .font(.subheadline.monospaced())
                        .foregroundStyle(Color.secondary)
                }
                .lineLimit(1)

                Spacer(minLength: 0)

                if let lastUsed = host.lastUsed {
                    Text(lastUsed, format: .relative(presentation: .named, unitsStyle: .narrow))
                        .font(.footnote)
                        .foregroundStyle(Color.secondary)
                }
            }
        }
        .accessibilityValue(store.isConnected(host) ? "Connected" : "")
        .accessibilityHint("Connects to this server")
        .swipeActions(edge: .trailing) {
            Button("Delete", systemImage: "trash") { deleting = true }
                .tint(.red)
            Button("Edit", systemImage: "pencil", action: edit)
                .tint(.gray)
        }
        .contextMenu {
            Button("Connect", systemImage: "bolt.horizontal") { store.connect(host) }
            Button("Edit", systemImage: "pencil", action: edit)
            Button("Delete", systemImage: "trash", role: .destructive) { deleting = true }
        }
        .confirmationDialog("Delete \(host.title)?", isPresented: $deleting, titleVisibility: .visible) {
            Button("Delete Host", role: .destructive) { store.delete(host) }
        } message: {
            Text("Its open sessions close and its saved password is erased.")
        }
    }
}

struct HostBadge: View {
    let initials: String
    let filled: Bool
    let connected: Bool

    var body: some View {
        Text(initials)
            .font(.footnote.bold())
            .foregroundStyle(filled ? Color(uiColor: .systemBackground) : Color.primary)
            .frame(width: 38, height: 38)
            .background(filled ? Color.primary : Color.clear, in: .rect(cornerRadius: 12))
            .overlay {
                RoundedRectangle(cornerRadius: 12)
                    .strokeBorder(filled ? AnyShapeStyle(Color.clear) : AnyShapeStyle(.separator), lineWidth: 1.5)
            }
            .overlay(alignment: .bottomTrailing) {
                if connected {
                    Circle()
                        .fill(.green)
                        .stroke(Color(uiColor: .secondarySystemGroupedBackground), lineWidth: 2)
                        .frame(width: 12, height: 12)
                        .offset(x: 3, y: 3)
                }
            }
            .accessibilityHidden(true)
    }
}

struct HostSearchView: View {
    @Environment(AppStore.self) private var store
    @State private var query = ""
    @State private var editing: HostDraft?

    var body: some View {
        NavigationStack {
            List(results) { host in
                HostRow(host: host, edit: { editing = HostDraft(host) })
            }
            .overlay {
                if results.isEmpty, !query.isEmpty {
                    ContentUnavailableView.search(text: query)
                }
            }
            .navigationTitle("Search")
            .searchable(text: $query, placement: .navigationBarDrawer(displayMode: .always), prompt: "Name, address or folder")
            .textInputAutocapitalization(.never)
            .autocorrectionDisabled()
            .sheet(item: $editing) { draft in
                HostEditor(draft: draft)
            }
        }
    }

    private var results: [Host] {
        query.isEmpty ? store.hosts : store.hosts.filter { $0.matches(query) }
    }
}
