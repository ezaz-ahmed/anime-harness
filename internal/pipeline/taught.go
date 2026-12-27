package pipeline

import (
	"path/filepath"
	"slices"
)

// taughtWord is one word of data/<series>/taught.json: a word that has a finished clip.
type taughtWord struct {
	EntryID int    `json:"entryId"`
	Word    string `json:"word"`
}

// taughtElsewhere reads the words that the other series in dataDir already teach.
func taughtElsewhere(dataDir, series string) ([]taughtWord, error) {
	paths, err := filepath.Glob(filepath.Join(dataDir, "*", "taught.json"))
	if err != nil {
		return nil, err
	}
	var out []taughtWord
	for _, p := range paths {
		if filepath.Base(filepath.Dir(p)) == series {
			continue
		}
		var words []taughtWord
		if err := ReadJSON(p, &words); err != nil {
			return nil, err // going on would repeat words without telling anyone
		}
		out = append(out, words...)
	}
	return out, nil
}

// repeats reports that another series teaches this word, in any spelling.
func (c choice) repeats(taught []taughtWord) bool {
	return slices.ContainsFunc(taught, func(w taughtWord) bool { return w.EntryID == c.Entry.ID || w.Word == c.Head })
}

func saveTaught(path string, jobs []job) error {
	words := []taughtWord{}
	for _, j := range jobs {
		if exists(filepath.Join(j.folder, "clip.mp4")) {
			words = append(words, taughtWord{j.lesson.EntryID, j.lesson.Head})
		}
	}
	return WriteJSON(path, words)
}
