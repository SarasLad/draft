# draft

A small terminal tool for writing and publishing the Markdown posts of an Astro site.

<p align="center">
  <img src="assets/draft.png" width="800" alt="Project screenshot">
</p>

## Install

Needs Go and Git. No download needed:

    go install github.com/SarasLad/draft@latest

Or, from a cloned copy of this repo:

    go install .

Then run `draft` from any terminal. The first time, it asks for your site, as a folder or a Git URL, and remembers it. With a URL, `draft` clones the site into its settings folder for you. Press `r` to switch.

## Keys

| Key | Action |
| --- | --- |
| n | new post (starts as a draft) |
| e / Enter | edit in VS Code (Notepad on Windows, nano elsewhere, if VS Code is missing) |
| d | switch between draft and live |
| f | tidy the Markdown, with a preview before saving |
| x, then y | delete |
| p, then y | commit, pull and push |
| r | switch sites: enter a folder or Git URL |
| q | quit |

## What it expects

- Posts in a folder under `src/pages`. `draft` picks the one with the most Markdown; use `-dir` to choose another.
- New posts copy the layout of your newest post.
- Drafts are files starting with `_`. Your site has to leave them out of post lists, and they are still pushed to your repo.
- Publishing needs the repo on `main` and commits only the Markdown posts.

## Writing a post

1. Press `n`, type a title and press Enter. The post opens in your editor as a draft.
2. Write below the second `---`, fill in `description`, and save.
3. Back in `draft`, press `d` to make it live.
4. Preview with `npm run dev` in your site folder.
5. Press `p`, then `y`, to publish.