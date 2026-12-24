package vault

import (
	"slices"
	"strings"
)

const FolderSep = "/"

func CleanFolder(path string) string {
	var parts []string

	for _, location := range strings.Split(path, FolderSep) {
		if location = strings.TrimSpace(location); location != "" && location != "." && location != ".." {
			parts = append(parts, location)
		}
	}

	return strings.Join(parts, FolderSep)
}

func FolderParent(path string) string {
	index := strings.LastIndex(path, FolderSep)

	if index < 0 {
		return ""
	}

	return path[:index]
}

func FolderName(path string) string {
	return path[strings.LastIndex(path, FolderSep)+1:]
}

func InFolder(path, folder string) bool {
	return path == folder || strings.HasPrefix(path, folder+FolderSep)
}

func reparent(path, from, to string) string {
	if !InFolder(path, from) {
		return path
	}

	return CleanFolder(to + strings.TrimPrefix(path, from))
}

func (data Data) AllFolders() []string {
	seen := map[string]struct{}{}
	add := func(path string) {
		for path = CleanFolder(path); path != ""; path = FolderParent(path) {
			seen[path] = struct{}{}
		}
	}

	for _, folder := range data.Folders {
		add(folder)
	}

	for _, host := range data.Hosts {
		add(host.Group)
	}

	out := make([]string, 0, len(seen))

	for file := range seen {
		out = append(out, file)
	}

	slices.SortFunc(out, func(first, second string) int {
		return strings.Compare(strings.ToLower(first), strings.ToLower(second))
	})
	return out
}

func (vault *Vault) CreateFolder(path string) error {
	path = CleanFolder(path)

	if path == "" {
		return nil
	}

	return vault.update(func(data *Data) {
		if !slices.Contains(data.Folders, path) {
			data.Folders = append(data.Folders, path)
		}
	})
}

func (vault *Vault) RenameFolder(from, to string) error {
	from, to = CleanFolder(from), CleanFolder(to)

	if from == "" || to == "" || from == to || InFolder(to, from) {
		return nil
	}

	return vault.update(func(data *Data) {
		for index, folder := range data.Folders {
			data.Folders[index] = reparent(CleanFolder(folder), from, to)
		}

		if !slices.Contains(data.Folders, to) {
			data.Folders = append(data.Folders, to)
		}

		data.Folders = compactFolders(data.Folders)

		for index := range data.Hosts {
			data.Hosts[index].Group = reparent(CleanFolder(data.Hosts[index].Group), from, to)
		}
	})
}

func (vault *Vault) DeleteFolder(path string) error {
	path = CleanFolder(path)

	if path == "" {
		return nil
	}

	parent := FolderParent(path)

	return vault.update(func(data *Data) {
		data.Folders = slices.DeleteFunc(data.Folders, func(file string) bool { return InFolder(CleanFolder(file), path) })

		for index := range data.Hosts {
			if InFolder(CleanFolder(data.Hosts[index].Group), path) {
				data.Hosts[index].Group = parent
			}
		}
	})
}

func (vault *Vault) MoveHost(id, folder string) error {
	folder = CleanFolder(folder)

	return vault.update(func(data *Data) {
		for index := range data.Hosts {
			if data.Hosts[index].ID == id {
				data.Hosts[index].Group = folder
			}
		}
	})
}

func compactFolders(in []string) []string {
	out := in[:0]
	seen := map[string]struct{}{}

	for _, file := range in {
		if _, ok := seen[file]; ok || file == "" {
			continue
		}

		seen[file] = struct{}{}
		out = append(out, file)
	}

	return out
}
