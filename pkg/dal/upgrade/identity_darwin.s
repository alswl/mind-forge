#include "textflag.h"

TEXT procPIDInfo<>(SB), NOSPLIT, $0-0
	JMP libc_proc_pidinfo(SB)

GLOBL ·procPIDInfoAddress(SB), RODATA, $8
DATA ·procPIDInfoAddress(SB)/8, $procPIDInfo<>(SB)
