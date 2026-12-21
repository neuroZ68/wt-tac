package wtcontent

import (
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/klauspost/compress/zstd"
	"github.com/maxsupermanhd/wrpl-inspector/v3/wrpl"
)

type GameFilesLoader struct {
	files  GameFilesProvider
	lock   sync.Mutex
	vromfs map[string]*loadedVROMFS
}

type loadedVROMFS struct {
	files map[string][]byte
	names []string
	dec   *zstd.Decoder
}

// LoadGameFiles calls load with a loader that reads each vromfs, its name
// map and its zstd dictionaries once. When load returns, the loader closes
// and drops them, so keep only parsed results.
func LoadGameFiles(files GameFilesProvider, load func(l *GameFilesLoader) error) error {
	l := &GameFilesLoader{
		files:  files,
		vromfs: map[string]*loadedVROMFS{},
	}
	defer func() {
		l.lock.Lock()
		defer l.lock.Unlock()
		for _, v := range l.vromfs {
			v.dec.Close()
		}
		l.files = nil
		l.vromfs = nil
	}()
	return load(l)
}

func (l *GameFilesLoader) mount(vromfs string) (*loadedVROMFS, error) {
	if l.vromfs == nil {
		return nil, errors.New("game files loader is used after its load function returned")
	}
	if v, ok := l.vromfs[vromfs]; ok {
		return v, nil
	}
	f, err := l.files.Open(vromfs)
	if err != nil {
		return nil, err
	}
	raw, err := io.ReadAll(f)
	err = errors.Join(err, f.Close())
	if err != nil {
		return nil, fmt.Errorf("%s: %w", vromfs, err)
	}
	r, err := ReadVROMFS(raw)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", vromfs, err)
	}
	v := &loadedVROMFS{files: r.Files}
	if nm, ok := r.Files["\xff?nm"]; ok {
		v.names, err = wrpl.ParseNameMap(nm)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", vromfs, err)
		}
	}
	var decOpts []zstd.DOption
	for name, data := range r.Files {
		if strings.HasSuffix(name, ".dict") {
			decOpts = append(decOpts, zstd.WithDecoderDicts(data))
		}
	}
	v.dec, err = zstd.NewReader(nil, decOpts...)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", vromfs, err)
	}
	l.vromfs[vromfs] = v
	return v, nil
}

func (l *GameFilesLoader) Paths(vromfs string) ([]string, error) {
	l.lock.Lock()
	defer l.lock.Unlock()
	v, err := l.mount(vromfs)
	if err != nil {
		return nil, err
	}
	return slices.Sorted(maps.Keys(v.files)), nil
}

func (l *GameFilesLoader) find(vromfs, path string) (*loadedVROMFS, []byte, error) {
	v, err := l.mount(vromfs)
	if err != nil {
		return nil, nil, err
	}
	data, ok := v.files[path]
	if !ok {
		return nil, nil, fmt.Errorf("%s: no file %s", vromfs, path)
	}
	return v, data, nil
}

func (l *GameFilesLoader) File(vromfs, path string) ([]byte, error) {
	l.lock.Lock()
	defer l.lock.Unlock()
	_, data, err := l.find(vromfs, path)
	if err != nil {
		return nil, err
	}
	return data, nil
}

func (l *GameFilesLoader) Blk(vromfs, path string) (map[string]any, error) {
	l.lock.Lock()
	defer l.lock.Unlock()
	v, data, err := l.find(vromfs, path)
	if err != nil {
		return nil, err
	}
	ret, err := wrpl.ParseBlkWithDecoder(data, v.names, v.dec)
	if err != nil {
		return nil, fmt.Errorf("%s: %s: %w", vromfs, path, err)
	}
	return ret, nil
}
