// SPDX-License-Identifier: Unlicense OR MIT

package ops

// ShaderDataChunkFloats is the number of float32 parameters one
// TypeShaderData op carries. A paint.ShaderOp writes its TypeShader op
// followed by ceil(n/ShaderDataChunkFloats) data ops; op sizes are a byte,
// so parameters travel in fixed chunks rather than one variable-length op.
const ShaderDataChunkFloats = 60
