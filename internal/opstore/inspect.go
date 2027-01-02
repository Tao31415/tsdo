package opstore

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"fmt"
	"hash"
	"os"
	"path/filepath"
	"strings"

	"encoding/json/jsontext"
	"tsdo/internal/control"
	"tsdo/internal/model"
	"tsdo/internal/persist"
)

type FileState string

const (
	FileMissing   FileState = "missing"
	FileStable    FileState = "stable"
	FilePending   FileState = "pending"
	FileInvalid   FileState = "invalid"
	FileUnknown   FileState = "unknown_suffix"
	FileReplaced  FileState = "identity_replaced"
	FileShortened FileState = "shortened"
	FileRewritten FileState = "prefix_rewritten"
)

// Identity is comparable via os.SameFile only on this machine. The raw
// digest covers all bytes, including duplicate records and untrusted tails.
// Prefix is the protocol digest of only the verified operations.
type FileReport struct {
	Node          string      `json:"node"`
	Path          string      `json:"path"`
	State         FileState   `json:"state"`
	Identity      os.FileInfo `json:"-"`
	Bytes         int64       `json:"bytes"`
	SHA256        string      `json:"sha256"`
	Lines         int         `json:"lines"`
	Duplicates    int         `json:"duplicates"`
	ContinuousSeq uint64      `json:"continuous_seq"`
	Prefix        string      `json:"prefix,omitempty"`
	Reason        string      `json:"reason,omitempty"`
}

type fileProof struct {
	info os.FileInfo
	raw  hash.Hash
}

type origin struct {
	FileReport
	ops      []model.Op
	receipts []control.Proof
	proof    fileProof
	gap      [2]uint64
}

// Inspect never repairs or acknowledges an external change. In particular,
// an externally appended valid suffix does not advance the live writer.
func (l *Log) Inspect(node string) (FileReport, error) {
	if !ValidNode(node) {
		return FileReport{}, fmt.Errorf("invalid origin")
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	o, err := l.readOrigin(node)
	if err == nil && len(o.ops) > 0 {
		var d digest
		for _, op := range o.ops {
			d = nextDigest(d, op)
		}
		o.Prefix = hex.EncodeToString(d[:])
	}
	return o.FileReport, err
}

func (l *Log) readOrigin(node string) (origin, error) {
	path := filepath.Join(l.dir, node+".jsonl")
	o := origin{FileReport: FileReport{Node: node, Path: path, State: FileStable}}
	if !l.sameDirectory() {
		o.State = FileReplaced
		o.Reason = "origin directory changed"
		return o, nil
	}
	data, info, err := persist.ReadRegular(path, 0)
	if os.IsNotExist(err) {
		o.State = FileMissing
		return o, nil
	}
	if err == persist.ErrChanged {
		o.State = FileReplaced
		o.Reason = "origin changed or is not regular"
		return o, nil
	}
	if err != nil {
		return o, err
	}
	o.Identity = info
	o.Bytes = info.Size()
	o.proof = fileProof{info: info, raw: sha256.New()}
	o.proof.raw.Write(data)
	o.SHA256 = hex.EncodeToString(o.proof.raw.Sum(nil))
	if prev, ok := l.proofs[node]; ok {
		switch {
		case !os.SameFile(prev.info, info):
			o.State = FileReplaced
			o.Reason = "origin file identity changed"
		case o.Bytes < prev.info.Size():
			o.State = FileShortened
			o.Reason = "origin file shortened"
		default:
			prefix := sha256.Sum256(data[:prev.info.Size()])
			if !bytes.Equal(prefix[:], prev.raw.Sum(nil)) {
				o.State = FileRewritten
				o.Reason = "origin prefix changed"
			}
		}
		if o.State != FileStable {
			return o, nil
		}
	}
	o.scan(data)
	o.ContinuousSeq = uint64(len(o.ops))
	return o, nil
}

// Only contiguous, newline-terminated records can enter a vector or the
// materialized store. Never sort, skip a bad line or bridge a gap.
func (o *origin) scan(data []byte) {
	for len(data) > 0 {
		line, rest, complete := bytes.Cut(data, []byte{'\n'})
		data = rest
		o.Lines++
		if !complete {
			o.State = FilePending
			o.Reason = "final non-empty line has no newline"
			return
		}
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		op, receipt, ok := decodeOp(line)
		if !ok || op.Node != o.Node {
			o.State = FileInvalid
			o.Reason = fmt.Sprintf("line %d: invalid operation", o.Lines)
			return
		}
		next := uint64(len(o.ops)) + 1
		switch {
		case op.Seq == next:
			if len(receipt) > 0 {
				proof, err := control.DecodeProof(receipt, op)
				if err != nil {
					o.State = FileInvalid
					o.Reason = "invalid local receipt"
					return
				}
				o.receipts = append(o.receipts, proof)
			}
			o.ops = append(o.ops, op)
		case op.Seq > next:
			o.State = FileUnknown
			o.gap = [2]uint64{next, op.Seq - 1}
			o.Reason = fmt.Sprintf("line %d: expected sequence %d", o.Lines, next)
			return
		case len(receipt) == 0 && sameOperation(o.ops[op.Seq-1], op) && !o.hasReceipt(op.ID):
			o.Duplicates++
		default:
			// Neither claim at this position is uniquely verified.
			o.ops = o.ops[:op.Seq-1]
			o.State = FileInvalid
			o.Reason = fmt.Sprintf("line %d: conflicting duplicate", o.Lines)
			return
		}
	}
}

func sameOperation(a, b model.Op) bool {
	x, err := json.Marshal(a)
	y, other := json.Marshal(b)
	return err == nil && other == nil && bytes.Equal(x, y)
}

func (o *origin) hasReceipt(id string) bool {
	for _, z := range o.receipts {
		if z.Operation == id {
			return true
		}
	}
	return false
}
func decodeOp(line []byte) (model.Op, []byte, bool) {
	// Distinguish a real zero clock from a missing clock or null member.
	var raw struct {
		model.Op
		Receipt jsontext.Value `json:"local_receipt"`
		Clock   struct {
			Wall    *int64  `json:"wall"`
			Counter *uint32 `json:"counter"`
			Node    string  `json:"node"`
		} `json:"hlc"`
	}
	if jsonv2.Unmarshal(line, &raw, jsonv2.RejectUnknownMembers(true)) != nil || raw.Clock.Wall == nil || raw.Clock.Counter == nil {
		return model.Op{}, nil, false
	}
	raw.Op.HLC = model.HLC{Wall: *raw.Clock.Wall, Counter: *raw.Clock.Counter, Node: raw.Clock.Node}
	op, ok := normalize(raw.Op)
	return op, raw.Receipt, ok
}

// Legacy operations may omit the ID and the clock origin. Both defaults
// apply before field merging, comparison and prefix indexing, in memory only.
func normalize(op model.Op) (model.Op, bool) {
	if !ValidNode(op.Node) || op.Seq == 0 || strings.TrimSpace(op.Target) == "" {
		return model.Op{}, false
	}
	id := fmt.Sprintf("%s:%d", op.Node, op.Seq)
	if op.ID == "" {
		op.ID = id
	}
	if op.HLC.Node == "" {
		op.HLC.Node = op.Node
	}
	if op.ID != id || op.HLC.Node != op.Node {
		return model.Op{}, false
	}
	switch op.Kind {
	case model.KindListCreate, model.KindListUpdate, model.KindListDelete,
		model.KindTodoCreate, model.KindTodoUpdate, model.KindTodoDelete, model.KindTodoRestore:
	default:
		return model.Op{}, false
	}
	for _, v := range op.Fields {
		switch v.(type) {
		case string, bool, int, int64, uint64, float64, float32, nil:
		default:
			return model.Op{}, false
		}
	}
	return op, true
}
