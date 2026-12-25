import SwiftUI

struct HostsView: View {
    @Environment(AppStore.self) private var store
    @State private var editing: HostDraft?
    @State private var folder: String?

    var body: some View {
        @Bindable var store = store

        NavigationStack(path: $store.terminals) {
            List {
                if !store.sessions.isEmpty {
                    SessionCards()
                        .modifier(LooseRow())
                }

                if folders.count > 1 {
                    FolderFilter(folders: folders, selection: $folder)
                        .modifier(LooseRow())
                }

                ForEach(hosts) { host in
                    HostRow(host: host, edit: { editing = HostDraft(host) })
                }
            }
            .listStyle(.plain)
            .scrollEdgeEffectStyle(.soft, for: .top)
            .overlay {
                if store.hosts.isEmpty { empty }
            }
            .navigationTitle("Hosts")
            .navigationBarTitleDisplayMode(.inline)
            .navigationDestination(for: String.self) { id in
                TerminalScreen(id: id)
                    .id(id)
            }
            .toolbar(removing: .title)
            .toolbar {
                ToolbarItem(placement: .topBarLeading) {
                    Mark()
                        .fill(Color.primary)
                        .aspectRatio(Mark.aspectRatio, contentMode: .fit)
                        .frame(width: 58)
                        .accessibilityHidden(true)
                }
                .sharedBackgroundVisibility(.hidden)

                ToolbarItem(placement: .topBarPinnedTrailing) {
                    Button("Add Host", systemImage: "plus") { editing = HostDraft() }
                        .mainAction()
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

    private var folders: [String] {
        Set(store.hosts.map(\.folder))
            .filter { !$0.isEmpty }
            .sorted { $0.localizedStandardCompare($1) == .orderedAscending }
    }

    private var hosts: [Host] {
        let shown = store.hosts.filter { host in
            guard let folder, folders.count > 1, folders.contains(folder) else { return true }
            return host.folder == folder
        }

        return shown.sorted { ($0.lastUsed ?? .distantPast) > ($1.lastUsed ?? .distantPast) }
    }
}

private struct LooseRow: ViewModifier {
    func body(content: Content) -> some View {
        content
            .listRowInsets(EdgeInsets(top: 8, leading: 0, bottom: 0, trailing: 0))
            .listRowSeparator(.hidden)
    }
}

struct FolderFilter: View {
    let folders: [String]
    @Binding var selection: String?

    var body: some View {
        ScrollView(.horizontal) {
            HStack(spacing: 20) {
                choice("All", nil)

                ForEach(folders, id: \.self) { folder in
                    choice(folder, folder)
                }
            }
            .padding(.horizontal, 16)
        }
        .scrollIndicators(.hidden)
        .buttonStyle(.plain)
    }

    private func choice(_ name: String, _ folder: String?) -> some View {
        let selected = selection == folder || (folder == nil && !folders.contains(selection ?? ""))

        return Button { selection = folder } label: {
            Text(name)
                .font(.body.weight(selected ? .semibold : .medium))
                .foregroundStyle(selected ? Color.primary : Color.secondary)
                .frame(minHeight: 44)
                .contentShape(.rect)
        }
        .accessibilityAddTraits(selected ? .isSelected : [])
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
                VStack(alignment: .leading, spacing: 3) {
                    Text(host.title)
                        .font(.headline)
                        .foregroundStyle(Color.primary)
                    Text(host.detail)
                        .font(.footnote.monospaced())
                        .foregroundStyle(Color.secondary)
                }

                Spacer(minLength: 0)
                trailing
            }
            .lineLimit(1)
            .padding(.vertical, 4)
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

    @ViewBuilder
    private var trailing: some View {
        if store.isConnected(host) {
            StatusDot(phase: .connected)
        } else if let lastUsed = host.lastUsed {
            Text(lastUsed, format: .relative(presentation: .named, unitsStyle: .narrow))
                .font(.footnote)
                .foregroundStyle(Color.secondary)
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
            .listStyle(.plain)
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
