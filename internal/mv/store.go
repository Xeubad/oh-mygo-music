package mv

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Store 保存绑定和解析结果。
//
// 解析结果只存 URL、请求头和过期时间；登录凭据不在这里，
// 因为它属于系统凭据管理器，也因为它不该被写进普通数据文件。
type Store struct {
	path string

	mu   sync.Mutex
	data storeData
}

type storeData struct {
	Bindings map[string]Binding  `json:"bindings"`
	Resolved map[string]Resolved `json:"resolved"`
	// Selected 记录每首歌当前用哪个 MV 源；手动切换或自动匹配时更新。
	Selected map[string]SourceID `json:"selected,omitempty"`
}

// Open 读取磁盘上的数据；文件不存在时从空开始，让首次启动不用特殊处理。
func Open(path string) (*Store, error) {
	if path == "" {
		return nil, errors.New("mv: store needs a path")
	}
	s := &Store{path: path, data: newStoreData()}
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if len(raw) == 0 {
		return s, nil
	}
	if err := json.Unmarshal(raw, &s.data); err != nil {
		// 损坏时保留文件、从空开始，避免把听众的旧绑定直接覆盖掉。
		s.data = newStoreData()
		return s, nil
	}
	if s.data.Bindings == nil {
		s.data.Bindings = map[string]Binding{}
	}
	if s.data.Resolved == nil {
		s.data.Resolved = map[string]Resolved{}
	}
	if s.data.Selected == nil {
		s.data.Selected = map[string]SourceID{}
	}
	s.migrateLocked()
	return s, nil
}

func newStoreData() storeData {
	return storeData{Bindings: map[string]Binding{}, Resolved: map[string]Resolved{}, Selected: map[string]SourceID{}}
}

// migrateLocked 把旧版不带 MV 源的绑定搬到带源的新键。
// 键变了但内容不动，迁移失败也不丢数据：旧键仍能读，只是 CurrentBinding 找不到。
func (s *Store) migrateLocked() {
	bindings := make(map[string]Binding, len(s.data.Bindings))
	for _, b := range s.data.Bindings {
		b.MVSource = normalizeSource(b.MVSource)
		bindings[b.Key()] = b
	}
	s.data.Bindings = bindings
	// 旧数据每首歌只有一条绑定；补上当前源，CurrentBinding 才能稳定命中。
	for _, b := range s.data.Bindings {
		if _, ok := s.data.Selected[b.SongKey()]; !ok {
			s.data.Selected[b.SongKey()] = b.MVSource
		}
	}
}

// Binding 取一首歌在指定 MV 源的绑定。没有时返回零值和 false。
func (s *Store) Binding(source, trackID string, mvSource SourceID) (Binding, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, ok := s.data.Bindings[bindingKey(source, trackID, mvSource)]
	return b, ok
}

// CurrentBinding 取这首歌当前选中的绑定。选中记录缺失时退回任意一条，
// 这样旧数据或手写文件也不会让 MV 页突然变空。
func (s *Store) CurrentBinding(source, trackID string) (Binding, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := songKey(source, trackID)
	if selected, ok := s.data.Selected[key]; ok {
		if b, ok := s.data.Bindings[bindingKey(source, trackID, selected)]; ok {
			return b, true
		}
	}
	for _, b := range s.data.Bindings {
		if b.Source == source && b.TrackID == trackID {
			return b, true
		}
	}
	return Binding{}, false
}

// PutBinding 写入或替换指定源的那条绑定，并把它设为这首歌当前用的源。
func (s *Store) PutBinding(b Binding) error {
	b.UpdatedAt = time.Now()
	if b.MVSource == "" {
		b.MVSource = SourceBilibili
	}
	s.mu.Lock()
	s.data.Bindings[b.Key()] = b
	s.data.Selected[b.SongKey()] = b.MVSource
	// 换 MV 后旧的解析结果不再对应，顺手清掉，避免下次误用。
	delete(s.data.Resolved, b.VideoID)
	err := s.saveLocked()
	s.mu.Unlock()
	return err
}

// HasOtherSourceBinding 只用来提示：同名的歌在另一个音源已有 MV。
// 曲目 ID 跨音源不可比，所以用保存下来的歌名和歌手做弱匹配。
func (s *Store) HasOtherSourceBinding(source, name, artist string) bool {
	name, artist = normalize(name), normalize(artist)
	if name == "" {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, b := range s.data.Bindings {
		if b.Source == source || normalize(b.TrackName) != name {
			continue
		}
		if artist == "" || normalize(b.TrackArtist) == artist {
			return true
		}
	}
	return false
}

// SelectSource 把这首歌的当前源改成另一条已存在的绑定。
// 取流失败自动回退时用它，不新增绑定也不改动绑定内容。
func (s *Store) SelectSource(source, trackID string, mvSource SourceID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := bindingKey(source, trackID, mvSource)
	if _, ok := s.data.Bindings[key]; !ok {
		return nil
	}
	s.data.Selected[songKey(source, trackID)] = normalizeSource(mvSource)
	return s.saveLocked()
}

// DeleteBinding 只解除指定 MV 源的那条；其他源的绑定保留，方便切回去。
func (s *Store) DeleteBinding(source, trackID string, mvSource SourceID) error {
	s.mu.Lock()
	key := bindingKey(source, trackID, mvSource)
	if b, ok := s.data.Bindings[key]; ok {
		delete(s.data.Resolved, b.VideoID)
	}
	delete(s.data.Bindings, key)
	song := songKey(source, trackID)
	if selected, ok := s.data.Selected[song]; ok && selected == normalizeSource(mvSource) {
		delete(s.data.Selected, song)
	}
	err := s.saveLocked()
	s.mu.Unlock()
	return err
}

func (s *Store) ChangeOffset(source, trackID string, mvSource SourceID, delta int) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	key := bindingKey(source, trackID, mvSource)
	b, ok := s.data.Bindings[key]
	if !ok {
		return nil
	}
	b.OffsetMs = int(min(max(int64(b.OffsetMs)+int64(delta), -600000), 600000))
	s.data.Bindings[key] = b
	return s.saveLocked()
}

// Resolved 取一条仍然有效的解析结果；过期的当作没有，让调用方重新解析。
func (s *Store) Resolved(videoID string) (Resolved, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.data.Resolved[videoID]
	if !ok || r.Expired(time.Now()) {
		return Resolved{}, false
	}
	return r, true
}

// PutResolved 缓存解析结果，省掉重复的 playurl 请求。
func (s *Store) PutResolved(videoID string, r Resolved) error {
	s.mu.Lock()
	s.data.Resolved[videoID] = r
	err := s.saveLocked()
	s.mu.Unlock()
	return err
}

// saveLocked 先写临时文件再改名，避免半截文件把已有数据弄坏。调用方持锁。
func (s *Store) saveLocked() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}
