# draft

A small terminal tool for writing and publishing the Markdown posts of any site.

<p align="center">
  <img src="assets/draft.png" width="800" alt="Project screenshot">
</p>

## Install

Needs Go and Git. From this folder:

    go install .

Then run `draft` from any terminal. The first time, it asks where your site repo is and remembers the answer. To change it later, run `draft -repo /path/to/site`.

## Keys

| Key | Action |
| --- | --- |
| n | new post (starts as a draft) |
| e / Enter | edit in VS Code (Notepad on Windows, nano elsewhere, if VS Code is missing) |
| d | switch between draft and live |
| f | tidy the Markdown, with a preview before saving |
| x, then y | delete |
| p, then y | commit, pull and push |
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