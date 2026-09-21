package model

import "strings"

// Address is where one secret lives: the path of its folder and its key, the
// last segment. Wherever a single string is convenient (a URL, the CLI) the
// two are joined, "/jellyfin/db/PASSWORD", and the last segment is the key.
type Address struct {
	// Path is the folder's absolute path, "/" for the root.
	Path string
	// Key is the secret's name within that folder; it never contains "/".
	Key string
}

// ParseAddress reads an address from one string: the leading slash is
// optional, the last segment is the key and everything before it is the
// folder path. Both parts are validated by the rules no policy can turn off,
// so a read applies the same rules as a write without the policy.
func ParseAddress(s string) (Address, error) {
	raw := strings.TrimPrefix(s, string(PathSeparator))
	cut := strings.LastIndexByte(raw, PathSeparator)
	addr := Address{Path: RootPath, Key: raw[cut+1:]}
	if err := CheckKey(addr.Key); err != nil {
		return Address{}, err
	}
	if cut >= 0 {
		path, err := normalizePath(string(PathSeparator) + raw[:cut])
		if err != nil {
			return Address{}, err
		}
		addr.Path = path
	}
	return addr, nil
}

// NewAddress is the address of key inside the folder at path, with the path
// normalised. It is what a handler builds from a "?path=" and a key.
func NewAddress(path, key string) (Address, error) {
	folder, err := NormalizePath(path)
	if err != nil {
		return Address{}, err
	}
	if err := CheckKey(key); err != nil {
		return Address{}, err
	}
	return Address{Path: folder, Key: key}, nil
}

// String is the absolute address, "/jellyfin/db/PASSWORD".
func (a Address) String() string {
	if a.Path == RootPath {
		return RootPath + a.Key
	}
	return a.Path + string(PathSeparator) + a.Key
}

// Name is the address without its leading slash, "jellyfin/db/PASSWORD". It
// is what an identity's allow patterns are matched against; the same string
// is rebuilt in SQL by the predicates in internal/store. It is not what a
// sealed value is bound to: that is the secret's id and version, so an
// address can change without a value being sealed again.
func (a Address) Name() string {
	if a.Path == RootPath {
		return a.Key
	}
	return a.Path[1:] + string(PathSeparator) + a.Key
}
