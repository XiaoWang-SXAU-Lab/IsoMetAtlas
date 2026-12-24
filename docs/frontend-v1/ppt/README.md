# IsoMetAtlas two-slide deck

`IsoMetAtlas_two_slide_overview.pptx` (16:9, 13.333 × 7.5 in) lives in the repo
root; a PDF preview is next to it.

- **Slide 1 — Homepage.** Full-bleed 1600×900 CSS screenshot (3200×1800 px
  capture) of the real reference homepage at `#/`. No crop / letterbox.
- **Slide 2 — Figure 1, the evidence chain.** Five paper-style panels **a–e**
  follow the requested order: `a` Peak picking → `b` Light–heavy pairing →
  `c` Feature network → `d` Metabolite annotation → `e` Functional annotation.
  Panels use real chart canvases captured from the app at 2× (the interactive
  dataZoom sliders were cropped off for figure use; the underlying charts and
  values are unchanged). Panel `c` is a tall feature-network panel with the
  CL0007 graph, the real A/B MS1 relation overlay, a legend/focus/relation rail
  and the real mock-EIC apex facts. Caption boundaries (4-run subset, single
  QC, putative annotations, ClassyFire not run, stored not recomputed) are on
  the slide footer and in the speaker notes.

Rebuild:

```sh
/Users/shawn/.dsh/dsh-runtimes/dsh-primary-runtime/dependencies/python/bin/python3 \
  docs/frontend-v1/ppt/build_two_slide_ppt.py
```

Then render for QA (e.g. `document_render` at 144 DPI). Asset provenance:
`assets/homepage-1600x900.png` from `http://127.0.0.1:4173/` at 1600×900,
deviceScaleFactor 2, reduced motion; chart assets from the real step views
(`#/step/peak`, `pairing`, `network`, `annotation`, `pathway`) at 1600 px CSS
width / deviceScaleFactor 2. `assets/paper-bg.png` is a generated paper + dot
grid + soft teal/orange wash matching the homepage. Rendering notes: Avenir
Next / Menlo / Iowan Old Style (macOS system fonts).

## Clean image deliverables (3:2, title space)

Because the presenter builds the PPT themselves, the clean image versions live
in `figures/`:

| file | size | use |
| --- | --- | --- |
| `figures/IsoMetAtlas_homepage_3x2_title-space.png` | 3600 × 2400 (3:2) | Homepage screenshot with a blank top band (~15% height, 375 px) for the presenter's own title. |
| `figures/IsoMetAtlas_results_figure_3x2_title-space.png` | 2508 × 1672 (3:2) | Clean a–e results figure, no deck header/page number; top ~15% blank title band. |
| `figures/IsoMetAtlas_homepage_16x9_raw.png` | 3200 × 1800 (16:9) | Pure homepage screenshot with no band, if the title goes outside the image. |

The clean figure is built by `build_clean_figure.py` (a 3:2 source slide is
rendered through LibreOffice at 240 DPI and saved as PNG); the homepage clean
image is composed by extending the top of the 1600×900 screenshot with the
matching paper/dot background (375 px title band) and a hairline seam.
