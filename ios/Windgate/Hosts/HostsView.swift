import SwiftUI

struct HostsView: View {
    @Environment(AppStore.self) private var store
    @State private var editing: HostDraft?

    var body: some View {
        NavigationStack {
            List {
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
            Label("No Hosts", systemImage: "server.rack")
        } description: {
            Text("Add a server to connect to it with one tap.")
        } actions: {
            Button("Add Host") { editing = HostDraft() }
                .buttonStyle(.glassProminent)
        }
    }

    private var groups: [(name: String, hosts: [Host])] {
        Dictionary(grouping: store.hosts, by: \.folder)
            .map { (name: $0.key, hosts: $0.value) }
            .sorted { $0.name.localizedStandardCompare($1.name) == .orderedAscending }
    }
}

struct HostRow: View {
    let host: Host
    let edit: () -> Void

    @Environment(AppStore.self) private var store
    @State private var deleting = false

    var body: some View {
        Button { store.connect(host) } label: {
            HStack(spacing: 12) {
                Image(systemName: "apple.terminal")
                    .foregroundStyle(.tint)
                    .frame(width: 28)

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
        .accessibilityHint("Connects to this server")
        .swipeActions(edge: .trailing) {
            Button("Delete", systemImage: "trash") { deleting = true }
                .tint(.red)
            Button("Edit", systemImage: "pencil", action: edit)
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
            .searchable(text: $query, prompt: "Name, address or folder")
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
