//go:build arm && !noasm

#include "textflag.h"

TEXT ·floorNEON(SB), NOSPLIT, $0-16
	MOVW	dst+0(FP), R0
	MOVW	a+4(FP), R1
	MOVW	n+8(FP), R2
	MOVW	least+12(FP), R3
	WORD	$0xEEA03B10 // VDUP.32 q0, r3

flooreight:
	CMP	$8, R2
	BLT	floorfour

	WORD	$0xF461028D // VLD1.32 {d16-d19}, [r1]!
	WORD	$0xF2400FC0 // VMAX.F32 q8, q8, q0
	WORD	$0xF2422FC0 // VMAX.F32 q9, q9, q0
	WORD	$0xF440028D // VST1.32 {d16-d19}, [r0]!
	SUB	$8, R2
	B	flooreight

floorfour:
	CMP	$4, R2
	BLT	floordone

	WORD	$0xF4610A8D // VLD1.32 {d16-d17}, [r1]!
	WORD	$0xF2400FC0 // VMAX.F32 q8, q8, q0
	WORD	$0xF4400A8D // VST1.32 {d16-d17}, [r0]!

floordone:
	RET

TEXT ·leakyNEON(SB), NOSPLIT, $0-16
	MOVW	dst+0(FP), R0
	MOVW	a+4(FP), R1
	MOVW	n+8(FP), R2
	MOVW	alpha+12(FP), R3
	WORD	$0xEEA03B10 // VDUP.32 q0, r3

leakyeight:
	CMP	$8, R2
	BLT	leakyfour

	WORD	$0xF461028D // VLD1.32 {d16-d19}, [r1]!
	WORD	$0xF3404DD0 // VMUL.F32 q10, q8, q0
	WORD	$0xF3426DD0 // VMUL.F32 q11, q9, q0
	WORD	$0xF3F98660 // VCLT.F32 q12, q8, #0
	WORD	$0xF3F9A662 // VCLT.F32 q13, q9, #0
	WORD	$0xF35481F0 // VBSL q12, q10, q8
	WORD	$0xF356A1F2 // VBSL q13, q11, q9
	WORD	$0xF440828D // VST1.32 {d24-d27}, [r0]!
	SUB	$8, R2
	B	leakyeight

leakyfour:
	CMP	$4, R2
	BLT	leakydone

	WORD	$0xF4610A8D // VLD1.32 {d16-d17}, [r1]!
	WORD	$0xF3404DD0 // VMUL.F32 q10, q8, q0
	WORD	$0xF3F98660 // VCLT.F32 q12, q8, #0
	WORD	$0xF35481F0 // VBSL q12, q10, q8
	WORD	$0xF4408A8D // VST1.32 {d24-d25}, [r0]!

leakydone:
	RET
