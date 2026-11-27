package security

import (
	"errors"
	"net/url"
	"strconv"
)

const DefaultMachinePageSize = 100
const MaximumMachinePageSize = 500

func MachinePage(rawQuery string) (after string, limit int, err error) {
	query, err := url.ParseQuery(rawQuery)
	if err != nil {
		return "", 0, err
	}
	limit = DefaultMachinePageSize
	for key, values := range query {
		if len(values) != 1 {
			return "", 0, errors.New("pagination argument must occur once")
		}
		switch key {
		case "after":
			after = values[0]
			if !ID(after) {
				return "", 0, errors.New("invalid machine cursor")
			}
		case "limit":
			limit, err = strconv.Atoi(values[0])
			if err != nil || limit < 1 || limit > MaximumMachinePageSize {
				return "", 0, errors.New("invalid machine page size")
			}
		default:
			return "", 0, errors.New("unknown machine list argument")
		}
	}
	return after, limit, nil
}
