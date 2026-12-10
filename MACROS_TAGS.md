# Confluence built-in macros

Inventory based on the [Confluence Data Center 10.2 macro catalog](https://confluence.atlassian.com/conf102/macros-1875248291.html). The catalog covers macros provided by Confluence; Marketplace and user macros may add others.

`ac:name` is the storage-format macro identifier. The official catalog does not publish an identifier for Advanced Roadmaps, so inspect a page's storage format on the target Confluence instance before adding support for it. Roadmap Planner is listed as `roadmap`; Atlassian documents that it cannot be added by editing storage format.

| Category | UI macro name | `ac:name` | App status |
|---|---|---|---|
| Planning & Jira | Advanced Roadmaps | Not specified by the official catalog | Unsupported |
| Formatting & Panels | Anchor | `anchor` | Supported |
| Media & Files | Attachments | `attachments` | Unsupported |
| Content & Navigation | Blog Posts | `blog-posts` | Unsupported |
| Content & Navigation | Change History | `change-history` | Unsupported |
| Content & Data | Chart | `chart` | Unsupported |
| Other | Cheese | `cheese` | Unsupported |
| Content & Navigation | Children Display | `children` | Unsupported |
| Formatting & Panels | Code Block | `code` | Supported |
| Formatting & Panels | Column | `column` | Partial: rendered within Section |
| Content & Navigation | Content by Label | `contentbylabel` | Unsupported |
| Content & Navigation | Content by User | `contentbyuser` | Unsupported |
| Content & Navigation | Content Report Table | `content-report-table` | Unsupported |
| People & Teams | Contributors | `contributors` | Unsupported |
| People & Teams | Contributors Summary | `contributors-summary` | Unsupported |
| Content & Navigation | Create from Template | `create-from-template` | Unsupported |
| Content & Navigation | Create Space Button | `create-space-button` | Unsupported |
| Content & Navigation | Excerpt Include | `excerpt-include` | Supported |
| Content & Navigation | Excerpt | `excerpt` | Supported |
| Formatting & Panels | Expand | `expand` | Supported |
| Content & Navigation | Favorite Pages | `favorite` | Unsupported |
| Media & Files | Gallery | `gallery` | Unsupported |
| Content & Navigation | Global Reports | `global-reports` | Unsupported |
| Media & Files | HTML Include | `html-include` | Unsupported |
| Media & Files | HTML | `html` | Unsupported |
| People & Teams | IM Presence | `im` | Unsupported |
| Content & Navigation | Include Page | `include` | Supported |
| Formatting & Panels | Info, Tip, Note, and Warning | `info`, `tip`, `note`, `warning` | Supported |
| Planning & Jira | Jira Chart | `jirachart` | Unsupported |
| Planning & Jira | Jira Issues | `jira` | Unsupported |
| Content & Navigation | Labels List | `listlabels` | Unsupported |
| Content & Navigation | Livesearch | `livesearch` | Unsupported |
| Other | Loremipsum | `loremipsum` | Unsupported |
| Media & Files | Multimedia | `multimedia` | Unsupported |
| Content & Navigation | Navigation Map | `navmap` | Unsupported |
| People & Teams | Network | `network` | Unsupported |
| Formatting & Panels | Noformat | `noformat` | Supported |
| Media & Files | Office Excel | `viewxls` | Unsupported |
| Media & Files | Office PowerPoint | `viewppt` | Unsupported |
| Media & Files | Office Word | `viewdoc` | Unsupported |
| Content & Navigation | Page Index | `index` | Unsupported |
| Content & Navigation | Page Properties | `details` | Partial: renders child content only |
| Content & Navigation | Page Properties Report | `detailssummary` | Partial: CQL results and Page Properties table; `firstcolumn` and ordered `headings` supported (`columns` alias retained); comments/likes counts unsupported |
| Content & Navigation | Page Tree | `pagetree` | Unsupported |
| Content & Navigation | Page Tree Search | `pagetreesearch` | Unsupported |
| Formatting & Panels | Panel | `panel` | Supported |
| Media & Files | PDF | `pdf` | Unsupported |
| Content & Navigation | Popular Labels | `popular-labels` | Unsupported |
| People & Teams | Profile Picture | `profile-picture` | Unsupported |
| Content & Navigation | Recently Updated Dashboard | `recently-updated-dashboard` | Unsupported |
| Content & Navigation | Recently Updated | `recently-updated` | Unsupported |
| Content & Navigation | Recently Used Labels | `recently-used-labels` | Unsupported |
| Content & Navigation | Related Labels | `related-labels` | Unsupported |
| Planning & Jira | Roadmap Planner | `roadmap` | Unsupported; editor-only creation |
| Content & Navigation | RSS Feed | `rss` | Unsupported |
| Content & Navigation | Search Results | `search` | Unsupported |
| Formatting & Panels | Section | `section` | Supported |
| Media & Files | Space Attachments | `space-attachments` | Unsupported |
| Content & Navigation | Space Details | `space-details` | Unsupported |
| Content & Navigation | Spaces List | `spaces` | Unsupported |
| Formatting & Panels | Status | `status` | Supported |
| Content & Navigation | Table of Contents | `toc` | Recognized but skipped |
| Content & Navigation | Table of Content Zone | `toc-zone` | Unsupported |
| Content & Navigation | Task Report | `task-report` | Unsupported |
| People & Teams | Team Calendar | `team-calendar` | Unsupported |
| People & Teams | User List | `userlist` | Unsupported |
| People & Teams | User Profile | `userprofile` | Unsupported |
| Media & Files | View File | `view-file` | Supported |
| Media & Files | Widget Connector | `widget` | Unsupported |

The app also recognizes non-catalog macros such as `error`, `success`, `gliffy`, `sp-infobulle`, `underconstruction`, `tabs-group`, `tab-pane`, and `horizontal-nav-item`.

All macro handling lives in `internal/confluenceplugin`, including rendering,
remote content fetching, caching, and storage normalization. `include`,
`excerpt-include`, and `detailssummary` use the same dispatcher and rendering
pipeline as other macros. The crawler downloads referenced attachments.
In local-file mode, macros requiring remote content return an explicit error
because no Confluence connection is available.
