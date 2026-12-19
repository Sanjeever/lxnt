package oci

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/Sanjeever/lxnt/internal/linux"
)

var accountName = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_.-]*$`)

// 只读取合并后镜像内的普通文件，避免宿主账户数据库参与来宾身份解析。
func (tree *layerTree) accountRecords(path string, fields int, visit func([]string) error) error {
	f, ok := tree.entries[path]
	if !ok || f.Directory || f.Link != "" || len(f.Data) > 1<<20 || bytes.ContainsAny(f.Data, "\"\x00\r") {
		return fmt.Errorf("missing or unsupported /%s", path)
	}
	r := csv.NewReader(bytes.NewReader(f.Data))
	r.Comma, r.Comment, r.FieldsPerRecord, r.ReuseRecord = ':', '#', fields, true
	for {
		record, err := r.Read()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return fmt.Errorf("read /%s: %w", path, err)
		}
		if err := visit(record); err != nil {
			return fmt.Errorf("invalid /%s: %w", path, err)
		}
	}
}

func accountID(value string) (uint32, error) {
	id, err := strconv.ParseUint(value, 10, 32)
	if err != nil || id == 0xffffffff {
		return 0, fmt.Errorf("invalid account ID %q", value)
	}
	return uint32(id), nil
}

func (tree *layerTree) namedUser(name string) (linux.Owner, error) {
	var owner linux.Owner
	found := false
	err := tree.accountRecords("etc/passwd", 7, func(row []string) error {
		if row[0] != name {
			return nil
		}
		if found {
			return fmt.Errorf("duplicate user")
		}
		found = true
		var err error
		owner.UID, err = accountID(row[2])
		if err != nil {
			return err
		}
		owner.GID, err = accountID(row[3])
		return err
	})
	if err != nil {
		return linux.Owner{}, err
	}
	if !found {
		return linux.Owner{}, fmt.Errorf("no matching user in /etc/passwd")
	}
	// Docker 28.0.4 先加入主组，再追加 /etc/group 中的显式成员关系，允许重复。
	groups := []uint32{owner.GID}
	err = tree.accountRecords("etc/group", 4, func(row []string) error {
		if !slices.Contains(strings.Split(row[3], ","), name) {
			return nil
		}
		gid, err := accountID(row[2])
		if err != nil {
			return err
		}
		if len(groups) == 65536 {
			return fmt.Errorf("too many supplementary groups")
		}
		groups = append(groups, gid)
		return nil
	})
	if err != nil {
		return linux.Owner{}, err
	}
	return owner.WithGroups(groups), nil
}
