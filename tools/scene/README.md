# Background scene

Draws the street behind the night-city theme. `scene.py` places every object by
hand; `px.py` has the palette, the drawing helpers and the lighting. Running it
writes `scene.png` and `scene-2.png` (the few pixels of the second frame: the
cat's tail and the tower's red light) to the theme folder.

From the project root:

```
podman build -t scene tools/scene
podman run --rm --network none --read-only --cap-drop=ALL --userns=keep-id \
  --user "$(id -u):$(id -g)" \
  -v ./tools/scene:/scene:ro -v ./web/static/night-city:/out scene
```

The result is the same on every run, so `git diff --stat` shows whether a change
to the scripts changed the picture. The drawing rules are in
`web/static/night-city/DESIGN.md`.
