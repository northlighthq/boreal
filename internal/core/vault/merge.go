package vault

import "slices"

type MergeStats struct {
	Hosts      int
	Keys       int
	Forwards   int
	Snippets   int
	KnownHosts int
	Folders    int
	Conflicts  int
}

func (mergeStats MergeStats) Total() int {
	return mergeStats.Hosts + mergeStats.Keys + mergeStats.Forwards + mergeStats.Snippets + mergeStats.KnownHosts + mergeStats.Folders
}

func (vault *Vault) Merge(in Data) (MergeStats, error) {
	var st MergeStats

	err := vault.update(func(data *Data) {
		for _, host := range in.Hosts {
			data.Hosts = upsert(data.Hosts, host, func(host Host) string { return host.ID })
			st.Hosts++
		}

		for _, key := range in.Keys {
			data.Keys = upsert(data.Keys, key, func(key Key) string { return key.ID })
			st.Keys++
		}

		for _, forward := range in.Forwards {
			data.Forwards = upsert(data.Forwards, forward, func(forward Forward) string { return forward.ID })
			st.Forwards++
		}

		for _, snippet := range in.Snippets {
			data.Snippets = upsert(data.Snippets, snippet, func(snippet Snippet) string { return snippet.ID })
			st.Snippets++
		}

		for _, trigger := range in.Triggers {
			data.Triggers = upsert(data.Triggers, trigger, func(trigger Trigger) string { return trigger.ID })
		}

		for _, folder := range in.Folders {
			if !slices.Contains(data.Folders, folder) {
				data.Folders = append(data.Folders, folder)
				st.Folders++
			}
		}

		for _, knownHost := range in.KnownHosts {
			index := slices.IndexFunc(data.KnownHosts, func(known KnownHost) bool { return known.Host == knownHost.Host })

			switch {
			case index < 0:
				data.KnownHosts = append(data.KnownHosts, knownHost)
				st.KnownHosts++
			case data.KnownHosts[index].Key != knownHost.Key:
				st.Conflicts++
			}
		}
	})

	return st, err
}

func (vault *Vault) SavedPassphrases() int {
	count := 0

	for _, key := range vault.Snapshot().Keys {
		if key.Passphrase != "" {
			count++
		}
	}

	return count
}

func (vault *Vault) ForgetPassphrases() error {
	return vault.update(func(data *Data) {
		for index := range data.Keys {
			data.Keys[index].Passphrase = ""
		}
	})
}
