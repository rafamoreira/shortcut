## TODO

- Unify built-in asset rendering and template-directory rendering into a single pipeline.
  Today `renderTemplate` walks filesystem-backed templates while `renderLicense` renders a single in-memory asset through a separate path. As more global assets are added, this will keep branching.
  A better shape is a shared `RenderedFile` or similar abstraction that both sources feed into, with one writer responsible for path creation, permission handling, and final writes.
