# internal/skintype/iso/

## Responsibility

Software-rendered 3D skin types: `3dpfp` (stylized big-head perspective camera), `isohead`, `isobust`, `isobody` (true-proportion isometric views).

## Design

- `kind{name, size, mode, yaw, pitch}` implements `Renderer` + `Smooth`; `init()` registers all four at default size 256. `Prepare` parses optional `yaw` (-360..360) and `pitch` (-90..90) overriding default camera angles (camAzim -38/camElev 33 for `3dpfp`; isoAzim -45/isoElev 35.264 for others) and `Layers` (hat/jacket/sleeves/pants + AA 1–4).
- `iso.go render`: picks part list from `model.go` (`headParts`, `bigHeadParts`, `isoParts`; legacy/opaque-hat/slim aware), projects box faces via lookAt/perspective or ortho matrices, back-face-aware normals, simple directional lighting (`amb 0.5`, `dif 0.55`), builds screen triangles, rasterizes into supersampled color/z buffers using cached `texture` (`(64*K)^2` resampled atlas; masks overlays alpha<128) tiles in parallel (`parallel` workers up to min(GOMAXPROCS,4) for ≥512² buffers; output rows box-filtered in `resolve`). Supersampling `ss` = clamp(aa,1,4) limited by 2048/outSize and ≤2 for outSize>512. Buffer pool `sync.Pool`.
- `model.go`: pose constants and part/mesh layouts; `limbTextures` returns HD/legacy atlas origins; `box` geometry keys cached in `boxMemo` (`sync.Map`) from `raster.go`.
- `raster.go`: `buildBox` creates textured box geometry from Minecraft atlas UV rectangles; `raster` draws triangles per row band with barycentric weights, z-buffer, perspective-correct UVs, per-triangle shade LUT, row span optimization; math helpers (`mat`, `vec`, `mul`, `translate`, `rotX`, `perspective`, `ortho`, `lookAt`, etc.). Ported from tinybrickboy/mcskin-api tiny3d (MIT).

## Flow

`api → Prepare(params) → RenderFunc(sk, slim, size) → render(...) → *image.NRGBA`; `api.renderPNG` treats these as Smooth (re-renders larger when scaling, min 64 canvas).

## Integration

- Depends on `internal/skin`, `internal/skintype`; no `imgutil` (own rasterizer).
- Registered via `skintype/all`; represented in site `script.js` `ISO` group with `yaw`, `pitch`, `aa`, layer params.
- Tests: `hd_test.go`.
