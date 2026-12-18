package backup

import (
	"fmt"
	"sort"
)

// PlannedFile 是差异规划中的单个文件。
type PlannedFile struct {
	Path           string
	OldPath        string
	Size           int64
	BirthTimeNS    int64
	MtimeNS        int64
	Mode           uint32
	OldMode        uint32
	Hash           string
	ContentVersion int64
	Prev           *FileRecord
}

// DiffPlan 是一次备份的差异规划结果。
type DiffPlan struct {
	Unchanged         []PlannedFile
	Modified          []PlannedFile
	Added             []PlannedFile
	Deleted           []PlannedFile
	Renamed           []PlannedFile
	PermissionChanged []PlannedFile
}

// NeedsHash 判断扫描结果是否需要预先计算哈希用于变更判定或重命名匹配。
func NeedsHash(prev map[string]*FileRecord, cur ScannedFile) bool {
	old, ok := prev[cur.RelPath]
	if !ok {
		return true
	}
	if old.Size != cur.Size {
		return false
	}
	if old.BirthTimeNS == cur.BirthTimeNS && old.MtimeNS == cur.MtimeNS {
		return false
	}
	return true
}

// BuildDiff 基于上次文件列表与本次扫描结果（含按需计算的哈希）生成差异规划。
func BuildDiff(prevFiles []FileRecord, scanned []ScannedFile) DiffPlan {
	prev := make(map[string]*FileRecord, len(prevFiles))
	prevOrdered := make([]*FileRecord, 0, len(prevFiles))
	for i := range prevFiles {
		f := &prevFiles[i]
		prev[f.RelPath] = f
		prevOrdered = append(prevOrdered, f)
	}

	exists := make(map[string]bool, len(scanned))
	var plan DiffPlan
	var addedCandidates []PlannedFile

	for _, cur := range scanned {
		exists[cur.RelPath] = true
		old, ok := prev[cur.RelPath]
		if !ok {
			addedCandidates = append(addedCandidates, PlannedFile{
				Path:        cur.RelPath,
				Size:        cur.Size,
				BirthTimeNS: cur.BirthTimeNS,
				MtimeNS:     cur.MtimeNS,
				Mode:        cur.Mode,
				Hash:        cur.Hash,
			})
			continue
		}

		contentChanged := false
		switch {
		case old.Size != cur.Size:
			contentChanged = true
		case old.BirthTimeNS == cur.BirthTimeNS && old.MtimeNS == cur.MtimeNS:
			contentChanged = false
		default:
			// 大小一致但时间属性变化：比对 SHA-256。
			curHash := cur.Hash
			if curHash == "" {
				curHash = old.FileHash
			}
			contentChanged = curHash != old.FileHash
		}

		if contentChanged {
			hash := cur.Hash
			plan.Modified = append(plan.Modified, PlannedFile{
				Path:        cur.RelPath,
				Size:        cur.Size,
				BirthTimeNS: cur.BirthTimeNS,
				MtimeNS:     cur.MtimeNS,
				Mode:        cur.Mode,
				OldMode:     old.Mode,
				Hash:        hash,
				Prev:        old,
			})
			continue
		}

		// 内容未变更：hash 以原记录为准（若本次重新计算，两者一致）。
		hash := old.FileHash
		if cur.Hash != "" {
			hash = cur.Hash
		}
		if cur.Mode != old.Mode {
			plan.PermissionChanged = append(plan.PermissionChanged, PlannedFile{
				Path:           cur.RelPath,
				Size:           cur.Size,
				BirthTimeNS:    cur.BirthTimeNS,
				MtimeNS:        cur.MtimeNS,
				Mode:           cur.Mode,
				OldMode:        old.Mode,
				Hash:           hash,
				ContentVersion: old.ContentVersion,
				Prev:           old,
			})
		} else {
			plan.Unchanged = append(plan.Unchanged, PlannedFile{
				Path:           cur.RelPath,
				Size:           cur.Size,
				BirthTimeNS:    cur.BirthTimeNS,
				MtimeNS:        cur.MtimeNS,
				Mode:           cur.Mode,
				OldMode:        old.Mode,
				Hash:           hash,
				ContentVersion: old.ContentVersion,
				Prev:           old,
			})
		}
	}

	// 删除候选：上次存在但本次未扫描到。
	var deletedCandidates []*FileRecord
	for _, old := range prevOrdered {
		if !exists[old.RelPath] {
			deletedCandidates = append(deletedCandidates, old)
		}
	}

	// 重命名匹配：按 大小 + SHA-256 一一配对。
	sort.Slice(addedCandidates, func(i, j int) bool { return addedCandidates[i].Path < addedCandidates[j].Path })
	sort.Slice(deletedCandidates, func(i, j int) bool { return deletedCandidates[i].RelPath < deletedCandidates[j].RelPath })
	deletedByKey := make(map[string][]*FileRecord)
	for _, old := range deletedCandidates {
		key := diffKey(old.Size, old.FileHash)
		deletedByKey[key] = append(deletedByKey[key], old)
	}

	for _, cand := range addedCandidates {
		key := diffKey(cand.Size, cand.Hash)
		matched := false
		if cand.Hash != "" {
			if list := deletedByKey[key]; len(list) > 0 {
				old := list[0]
				deletedByKey[key] = list[1:]
				plan.Renamed = append(plan.Renamed, PlannedFile{
					Path:           cand.Path,
					OldPath:        old.RelPath,
					Size:           cand.Size,
					BirthTimeNS:    cand.BirthTimeNS,
					MtimeNS:        cand.MtimeNS,
					Mode:           cand.Mode,
					OldMode:        old.Mode,
					Hash:           cand.Hash,
					ContentVersion: old.ContentVersion,
					Prev:           old,
				})
				matched = true
			}
		}
		if !matched {
			plan.Added = append(plan.Added, cand)
		}
	}

	for _, old := range deletedCandidates {
		key := diffKey(old.Size, old.FileHash)
		if list := deletedByKey[key]; len(list) > 0 && list[0] == old {
			deletedByKey[key] = list[1:]
			plan.Deleted = append(plan.Deleted, PlannedFile{
				Path:           old.RelPath,
				Size:           old.Size,
				BirthTimeNS:    old.BirthTimeNS,
				MtimeNS:        old.MtimeNS,
				Mode:           old.Mode,
				OldMode:        old.Mode,
				Hash:           old.FileHash,
				ContentVersion: old.ContentVersion,
				Prev:           old,
			})
		}
	}

	return plan
}

func diffKey(size int64, hash string) string {
	return fmt.Sprintf("%d|%s", size, hash)
}
