# README design research

Date: 2026-12-07

## Benchmark selection

No formal award specifically for the selected README files was verified.
The first three projects below won GitHub's 2024 project awards, not
README awards. They are supplemented with community-curated examples
and technical-writing guidance, which more directly address README quality.

| Reference | Recognition / observed design | Applied to RunRaft |
| --- | --- | --- |
| [Ollama](https://github.com/ollama/ollama) | 2024 Awesome AI Award; short introduction, platform setup, direct CLI examples | One-sentence product promise, fast path to SSH |
| [screenshot-to-code](https://github.com/abi/screenshot-to-code) | 2024 Noteworthy Newcomer; capability demonstration and distinct onboarding routes | Show actual commands early; separate new-fork and existing-clone paths |
| [Prisma ORM](https://github.com/prisma/prisma) | 2024 Audience Choice; navigation links, explicit prerequisites and status caveats | Short navigation, clear prerequisites, honest maturity |
| [Gum](https://github.com/charmbracelet/gum) | Prominent CLI tool; branded hero, meaningful status badges and executable examples | Sailboat logo, CI badges, compact examples |
| [uv](https://github.com/astral-sh/uv) | Prominent CLI tool; concrete benefits, task-oriented examples, links to deeper docs | Benefit bullets, native Ansible example, user guide |
| [Awesome README](https://github.com/matiassingers/awesome-readme) | Community-curated examples including Terminal.Gui and Sniffnet | Meaningful visual identity, scannable hierarchy, direct documentation links |
| [GitHub README guidance](https://docs.github.com/en/repositories/managing-your-repositorys-settings-and-features/customizing-your-repository/about-readmes) | Purpose, getting started, help and maintainership; move lengthy documentation elsewhere | Landing page plus separate guide and test/development reference |

Award verification: [GitHub Awards 2024](https://blog.github.com/news-insights/company-news/celebrating-the-github-awards-2024-recipients/).
Additional writing guidance: [UK Technical Communication Awards 2026](https://istc.org.uk/professional-development-and-recognition/uk-technical-communication-awards/award-winners-2026/),
whose recognized entries include user-centered documentation architecture and
scannability.

## Editorial decisions

- The opening commands illustrate the workflow; the quick start below supplies
  prerequisites, authentication and fork instructions before execution.
- Preserve the original brand, six-command interface and truthful scope.
- Use only meaningful CI/license badges. Avoid fabricated coverage, version,
  download counts or performance promises.
- Use actual linked test evidence, not simulated terminal output or a claim
  that an unfinished regression passed.
- A small Mermaid architecture diagram communicates the distinct control
  and data planes. The Markdown text also explains the flow.
- Keep operational limits and security visible on the front page, but move
  detailed failure handling and test internals to dedicated documents.
- Retain the MIT license and link to issue reporting/contribution instructions.

The front page is intended to answer: what is this, why would I use it, how
do I start, what can I do, and where do I go for deeper information?
