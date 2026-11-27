package execution

import (
	"errors"
	"os/user"
	"strconv"
)

type Identity struct {
	UID, GID uint32
	Home     string
}

func LookupIdentity(name string) (*Identity, error) {
	if name == "" {
		return nil, nil
	}
	account, err := user.Lookup(name)
	if err != nil {
		return nil, err
	}
	uid, uidErr := strconv.ParseUint(account.Uid, 10, 32)
	gid, gidErr := strconv.ParseUint(account.Gid, 10, 32)
	if uidErr != nil || gidErr != nil || uid == 0 || gid == 0 || uid == 1<<32-1 || gid == 1<<32-1 {
		return nil, errors.New("workload requires a dedicated non-root guest account")
	}
	return &Identity{UID: uint32(uid), GID: uint32(gid), Home: account.HomeDir}, nil
}
