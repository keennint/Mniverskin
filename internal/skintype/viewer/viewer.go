// Package viewer serves the embeddable interactive 3D viewer at /3d/{player}.
package viewer

import (
	"net/http"

	"skinapi/internal/skin"
	"skinapi/internal/skintype"
)

func init() { skintype.Register(page{}) }

type page struct{}

func (page) Name() string    { return "3d" }
func (page) NeedsSkin() bool { return false }

func (page) Serve(w http.ResponseWriter, _ *http.Request, _ string, _ *skin.Skin) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=300")
	// The page reads the player from its own URL, so nothing user-supplied is written into the HTML.
	w.Write([]byte(html))
}

func (page) Metadata() skintype.RendererMeta {
	return skintype.RendererMeta{
		Name:        "3d",
		Label:       "3D Viewer",
		DefaultSize: 512,
		Desc:        "Interactive 3D skin viewer (WebGL).",
		Params: []skintype.ParamMeta{
			{Name: "model", Kind: "sel", Opts: []string{"slim", "classic"}, Types: []string{"3d"}, Vals: "slim, classic", Doc: "Override the detected arm model."},
			{Name: "priority", Kind: "sel", Opts: []string{"mojang", "elyby", "tlauncher", "skmedix", "drasl", "blessing", "littleskin", "blessing2", "blessing3"}, Types: []string{"3d"}, Vals: "mojang, elyby, tlauncher, skmedix, drasl, blessing, littleskin, blessing2, blessing3", Doc: "Comma-separated provider priority for skin lookup."},
			{Name: "bg", Kind: "sel", Opts: []string{"transparent", "0f172a"}, Types: []string{"3d"}, Vals: "transparent, 0f172a", Doc: "Background color (hex without #) or transparent."},
			{Name: "rotate", Kind: "sel", Opts: []string{"true", "false"}, Def: "true", Types: []string{"3d"}, Vals: "true, false", Doc: "Auto-rotate the figure."},
			{Name: "animation", Kind: "sel", Opts: []string{"walk", "run", "idle", "wave", "fly", "crouch"}, Def: "walk", Types: []string{"3d"}, Vals: "walk, run, idle, wave, fly, crouch", Doc: "Animation to play."},
			{Name: "cape", Kind: "sel", Opts: []string{"true", "false"}, Def: "true", Types: []string{"3d"}, Vals: "true, false", Doc: "Show cape if available."},
			{Name: "layers", Kind: "layers", Types: []string{"3d"}, Vals: "hat, jacket, sleeves, pants, lsleeve, rsleeve, lpants, rpants", Doc: "Set to 0 to hide that skin layer."},
		},
	}
}

const html = `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="UTF-8">
<meta name="viewport" content="width=device-width, initial-scale=1.0">
<title>Skin API 3D Viewer</title>
<link rel="icon" id="favicon" type="image/png" href="data:,">
<style>
  html, body { margin: 0; height: 100%; overflow: hidden; background: #0f172a; }
  canvas { display: block; cursor: grab; touch-action: none; }
  canvas:active { cursor: grabbing; }
  #status { position: fixed; inset: 0; display: grid; place-items: center; color: #94a3b8; font: 500 0.9rem system-ui, sans-serif; pointer-events: none; }
</style>
</head>
<body>
<canvas id="viewer" aria-label="3D skin viewer. Drag to rotate, scroll to zoom."></canvas>
<div id="status" role="status">Loading skin…</div>
<script src="/skinview3d.bundle.js"></script>
<script>
(async () => {
  const status = document.getElementById("status");
  const params = new URLSearchParams(location.search);
  let username = location.pathname.split("/").filter(Boolean)[1] || "";
  try { username = decodeURIComponent(username); } catch {}
  const encoded = encodeURIComponent(username);
  document.title = username + " · Skin API 3D";
  document.getElementById("favicon").href = "/avatar/" + encoded + "?size=64";

  const bg = params.get("bg") || "";
  if (bg === "transparent") {
    document.documentElement.style.background = document.body.style.background = "transparent";
  } else if (/^[0-9a-f]{6}$/i.test(bg)) {
    document.documentElement.style.background = document.body.style.background = "#" + bg;
  }
  if (typeof skinview3d === "undefined") { status.textContent = "Couldn't load the 3D viewer."; return; }

  let viewer;
  try {
    viewer = new skinview3d.SkinViewer({ canvas: document.getElementById("viewer"), width: innerWidth, height: innerHeight });
  } catch { status.textContent = "The 3D view needs WebGL, which isn't available here."; return; }

  viewer.zoom = 0.8;
  viewer.autoRotate = params.get("rotate") !== "false";
  viewer.autoRotateSpeed = 0.6;
  const animations = {
    walk: skinview3d.WalkingAnimation, run: skinview3d.RunningAnimation, idle: skinview3d.IdleAnimation,
    wave: skinview3d.WaveAnimation, fly: skinview3d.FlyingAnimation, crouch: skinview3d.CrouchAnimation,
  };
  const Animation = animations[params.get("animation") || "walk"];
  viewer.animation = Animation ? new Animation() : null;
  // Layer toggles use the same names as the image types: hat=0, jacket=0, sleeves=0, pants=0,
  // lsleeve/rsleeve/lpants/rpants=0, or layers=0 to hide every second layer.
  const off = n => params.get(n) === "0" || params.get(n) === "false";
  const allOff = off("layers");
  const flag = n => !allOff && !off(n);
  const sleeves = flag("sleeves"), pants = flag("pants");
  const hideLayers = () => {
    const sk = viewer.playerObject.skin;
    const set = (part, on) => { part.outerLayer.visible = on; };
    set(sk.head, flag("hat"));
    set(sk.body, flag("jacket"));
    set(sk.leftArm, sleeves && flag("lsleeve"));
    set(sk.rightArm, sleeves && flag("rsleeve"));
    set(sk.leftLeg, pants && flag("lpants"));
    set(sk.rightLeg, pants && flag("rpants"));
  };
  addEventListener("resize", () => viewer.setSize(innerWidth, innerHeight));

  try {
    const priority = params.get("priority");
    const res = await fetch("/skin/" + encoded + (priority ? "?priority=" + encodeURIComponent(priority) : ""));
    if (!res.ok) throw new Error("HTTP " + res.status);
    const model = res.headers.get("X-Skin-Model") === "slim" ? "slim" : "default";
    const url = URL.createObjectURL(await res.blob());
    await viewer.loadSkin(url, { model });
    URL.revokeObjectURL(url);
    hideLayers();
    status.remove();
    if (params.get("cape") !== "false" && params.get("cape") !== "0") {
      try {
        const cres = await fetch("/cape/" + encoded + (priority ? "?priority=" + encodeURIComponent(priority) : ""));
        if (cres.ok) {
          const curl = URL.createObjectURL(await cres.blob());
          await viewer.loadCape(curl);
          URL.revokeObjectURL(curl);
        }
      } catch {}
    }
  } catch { status.textContent = "Skin not found"; }
})();
</script>
</body>
</html>
`
