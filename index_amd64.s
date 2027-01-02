//go:build amd64 && !purego && !appengine && !appenginevm && !tinygo && !race && !msan && !asan
// +build amd64,!purego,!appengine,!appenginevm,!tinygo,!race,!msan,!asan

#include "textflag.h"

// Require leaf 7, OSXSAVE, AVX, enabled XMM/YMM state and AVX2.
// In particular XGETBV must never execute without OSXSAVE.
TEXT ·supportsAVX2(SB), NOSPLIT, $0-1
	MOVB $0, ret+0(FP)
	XORL AX, AX
	CPUID
	CMPL AX, $7
	JB done
	MOVL $1, AX
	CPUID
	ANDL $0x18000000, CX
	CMPL CX, $0x18000000
	JNE done
	XORL CX, CX
	XGETBV
	ANDL $6, AX
	CMPL AX, $6
	JNE done
	MOVL $7, AX
	XORL CX, CX
	CPUID
	TESTL $32, BX
	JZ done
	MOVB $1, ret+0(FP)
done:
	RET

// Two unaligned 32-byte loads per complete block. Each movemask
// provides the low or high half of the corresponding blockMasks field.
TEXT ·classify64(SB), NOSPLIT, $0-24
	CMPB ·hasAVX2(SB), $0
	JE baseline
	// Keep the setup VEX-encoded. Legacy MOVD between YMM broadcasts
	// caused repeated AVX/SSE transitions on AMD EPYC.
	MOVQ src+0(FP), SI
	MOVQ dst+8(FP), DI
	MOVQ count+16(FP), CX
	MOVL $34, AX
	VMOVD AX, X0
	VPBROADCASTB X0, Y0
	MOVL $92, AX
	VMOVD AX, X1
	VPBROADCASTB X1, Y1
	MOVL $32, AX
	VMOVD AX, X2
	VPBROADCASTB X2, Y2
	MOVL $123, AX
	VMOVD AX, X3
	VPBROADCASTB X3, Y3
	MOVL $125, AX
	VMOVD AX, X4
	VPBROADCASTB X4, Y4
	MOVL $224, AX
	VMOVD AX, X5
	VPBROADCASTB X5, Y5
	VPXOR Y6, Y6, Y6
loop:
	VMOVDQU (SI), Y7
	VMOVDQU 32(SI), Y8
	VPCMPEQB Y0, Y7, Y9
	VPCMPEQB Y0, Y8, Y10
	VPMOVMSKB Y9, AX
	VPMOVMSKB Y10, DX
	MOVL AX, (DI)
	MOVL DX, 4(DI)

	// Folding bit 5 maps square brackets to braces.
	VPOR Y2, Y7, Y9
	VPOR Y2, Y8, Y10
	VPCMPEQB Y3, Y9, Y11
	VPCMPEQB Y3, Y10, Y12
	VPCMPEQB Y4, Y9, Y9
	VPCMPEQB Y4, Y10, Y10
	VPOR Y11, Y9, Y9
	VPOR Y12, Y10, Y10
	VPMOVMSKB Y9, AX
	VPMOVMSKB Y10, DX
	MOVL AX, 8(DI)
	MOVL DX, 12(DI)

	// Bytes below 32 have all three upper bits clear.
	VPAND Y5, Y7, Y9
	VPAND Y5, Y8, Y10
	VPCMPEQB Y6, Y9, Y9
	VPCMPEQB Y6, Y10, Y10
	VPMOVMSKB Y9, AX
	VPMOVMSKB Y10, DX
	MOVL AX, 16(DI)
	MOVL DX, 20(DI)

	VPCMPEQB Y1, Y7, Y9
	VPCMPEQB Y1, Y8, Y10
	VPMOVMSKB Y9, AX
	VPMOVMSKB Y10, DX
	MOVL AX, 24(DI)
	MOVL DX, 28(DI)
	ADDQ $64, SI
	ADDQ $32, DI
	DECQ CX
	JNZ loop
	VZEROUPPER
	RET
baseline:
	JMP ·classify64SSE2(SB)

// SSE2 is available on every AMD64 target. Write four 16-bit pieces
// of each field without reading beyond the last complete block.
TEXT ·classify64SSE2(SB), NOSPLIT, $0-24
	MOVQ src+0(FP), SI
	MOVQ dst+8(FP), DI
	MOVQ count+16(FP), CX
	MOVL $0x22222222, AX
	MOVD AX, X0
	PSHUFL $0, X0, X0
	MOVL $0x5c5c5c5c, AX
	MOVD AX, X1
	PSHUFL $0, X1, X1
	MOVL $0x20202020, AX
	MOVD AX, X2
	PSHUFL $0, X2, X2
	MOVL $0x7b7b7b7b, AX
	MOVD AX, X3
	PSHUFL $0, X3, X3
	MOVL $0x7d7d7d7d, AX
	MOVD AX, X4
	PSHUFL $0, X4, X4
	MOVL $0xe0e0e0e0, AX
	MOVD AX, X5
	PSHUFL $0, X5, X5
	PXOR X6, X6
block:
	MOVL $4, R8
part:
	MOVOU (SI), X7
	MOVO X7, X8
	PCMPEQB X0, X8
	PMOVMSKB X8, AX
	MOVW AX, (DI)
	MOVO X7, X8
	POR X2, X8
	MOVO X8, X9
	PCMPEQB X3, X8
	PCMPEQB X4, X9
	POR X9, X8
	PMOVMSKB X8, AX
	MOVW AX, 8(DI)
	MOVO X7, X8
	PAND X5, X8
	PCMPEQB X6, X8
	PMOVMSKB X8, AX
	MOVW AX, 16(DI)
	PCMPEQB X1, X7
	PMOVMSKB X7, AX
	MOVW AX, 24(DI)
	ADDQ $16, SI
	ADDQ $2, DI
	DECL R8
	JNZ part
	ADDQ $24, DI
	DECQ CX
	JNZ block
	RET
