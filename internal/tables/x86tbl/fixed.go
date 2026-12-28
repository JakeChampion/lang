package x86tbl

type FixedOp struct {
	Spellings  []string
	Bytes      []byte
	Repeatable bool
	Feature    Feature
}

var FixedOps = []FixedOp{
	{Spellings: []string{"ret"}, Bytes: []byte{0xC3}, Repeatable: true, Feature: Base},
	{Spellings: []string{"syscall"}, Bytes: []byte{0x0F, 0x05}, Feature: Base},
	{Spellings: []string{"leave"}, Bytes: []byte{0xC9}, Feature: Base},
	{Spellings: []string{"cld"}, Bytes: []byte{0xFC}, Feature: Base},
	{Spellings: []string{"std"}, Bytes: []byte{0xFD}, Feature: Base},
	{Spellings: []string{"nop"}, Bytes: []byte{0x90}, Repeatable: true, Feature: Base},
	{Spellings: []string{"int3"}, Bytes: []byte{0xCC}, Feature: Base},
	{Spellings: []string{"pause"}, Bytes: []byte{0xF3, 0x90}, Feature: SSE2},
	{Spellings: []string{"mfence"}, Bytes: []byte{0x0F, 0xAE, 0xF0}, Feature: SSE2},
	{Spellings: []string{"lfence"}, Bytes: []byte{0x0F, 0xAE, 0xE8}, Feature: SSE2},
	{Spellings: []string{"sfence"}, Bytes: []byte{0x0F, 0xAE, 0xF8}, Feature: SSE},
	{Spellings: []string{"cbtw", "cbw"}, Bytes: []byte{0x66, 0x98}, Feature: Base},
	{Spellings: []string{"cwtl", "cwde"}, Bytes: []byte{0x98}, Feature: Base},
	{Spellings: []string{"cltq", "cdqe"}, Bytes: []byte{0x48, 0x98}, Feature: Base},
	{Spellings: []string{"cwtd", "cwd"}, Bytes: []byte{0x66, 0x99}, Feature: Base},
	{Spellings: []string{"cltd", "cdq"}, Bytes: []byte{0x99}, Feature: Base},
	{Spellings: []string{"cqto", "cqo"}, Bytes: []byte{0x48, 0x99}, Feature: Base},
	{Spellings: []string{"lahf"}, Bytes: []byte{0x9F}, Feature: Base},
	{Spellings: []string{"sahf"}, Bytes: []byte{0x9E}, Feature: Base},
	{Spellings: []string{"pushfq", "pushf"}, Bytes: []byte{0x9C}, Feature: Base},
	{Spellings: []string{"popfq", "popf"}, Bytes: []byte{0x9D}, Feature: Base},
	{Spellings: []string{"ud2"}, Bytes: []byte{0x0F, 0x0B}, Feature: Base},
	{Spellings: []string{"hlt"}, Bytes: []byte{0xF4}, Feature: Base},
	{Spellings: []string{"cli"}, Bytes: []byte{0xFA}, Feature: Base},
	{Spellings: []string{"sti"}, Bytes: []byte{0xFB}, Feature: Base},
	{Spellings: []string{"rdmsr"}, Bytes: []byte{0x0F, 0x32}, Feature: Base},
	{Spellings: []string{"rdtsc"}, Bytes: []byte{0x0F, 0x31}, Feature: Base},
	{Spellings: []string{"wrmsr"}, Bytes: []byte{0x0F, 0x30}, Feature: Base},
	{Spellings: []string{"iretq"}, Bytes: []byte{0x48, 0xCF}, Feature: Base},

	{Spellings: []string{"movsb"}, Bytes: []byte{0xA4}, Repeatable: true, Feature: Base},
	{Spellings: []string{"movsw"}, Bytes: []byte{0x66, 0xA5}, Repeatable: true, Feature: Base},
	{Spellings: []string{"movsd", "movsl"}, Bytes: []byte{0xA5}, Repeatable: true, Feature: Base},
	{Spellings: []string{"movsq"}, Bytes: []byte{0x48, 0xA5}, Repeatable: true, Feature: Base},
	{Spellings: []string{"stosb"}, Bytes: []byte{0xAA}, Repeatable: true, Feature: Base},
	{Spellings: []string{"stosw"}, Bytes: []byte{0x66, 0xAB}, Repeatable: true, Feature: Base},
	{Spellings: []string{"stosl"}, Bytes: []byte{0xAB}, Repeatable: true, Feature: Base},
	{Spellings: []string{"stosq"}, Bytes: []byte{0x48, 0xAB}, Repeatable: true, Feature: Base},
	{Spellings: []string{"lodsb"}, Bytes: []byte{0xAC}, Repeatable: true, Feature: Base},
	{Spellings: []string{"lodsw"}, Bytes: []byte{0x66, 0xAD}, Repeatable: true, Feature: Base},
	{Spellings: []string{"lodsl"}, Bytes: []byte{0xAD}, Repeatable: true, Feature: Base},
	{Spellings: []string{"lodsq"}, Bytes: []byte{0x48, 0xAD}, Repeatable: true, Feature: Base},
	{Spellings: []string{"scasb"}, Bytes: []byte{0xAE}, Repeatable: true, Feature: Base},
	{Spellings: []string{"scasw"}, Bytes: []byte{0x66, 0xAF}, Repeatable: true, Feature: Base},
	{Spellings: []string{"scasl"}, Bytes: []byte{0xAF}, Repeatable: true, Feature: Base},
	{Spellings: []string{"scasq"}, Bytes: []byte{0x48, 0xAF}, Repeatable: true, Feature: Base},
	{Spellings: []string{"cmpsb"}, Bytes: []byte{0xA6}, Repeatable: true, Feature: Base},
	{Spellings: []string{"cmpsw"}, Bytes: []byte{0x66, 0xA7}, Repeatable: true, Feature: Base},
	{Spellings: []string{"cmpsd", "cmpsl"}, Bytes: []byte{0xA7}, Repeatable: true, Feature: Base},
	{Spellings: []string{"cmpsq"}, Bytes: []byte{0x48, 0xA7}, Repeatable: true, Feature: Base},
}
