const text = (kind, words) => ({
  object: 'block',
  id: `block-${kind}-${words.length}`,
  type: kind,
  has_children: false,
  [kind]: { rich_text: [{ type: 'text', plain_text: words }] },
})

const pages = {
  'page-returns': [
    text('heading_1', 'Returns'),
    text('paragraph', 'Worn shoes come back within thirty days, with the receipt.'),
    text('bulleted_list_item', 'Sale items are store credit only.'),
  ],
  'page-sizes': [
    text('heading_1', 'Sizes'),
    text('toggle', 'Order half a size up for wide feet.'),
    { object: 'block', id: 'block-image', type: 'image', has_children: false, image: {} },
  ],
}

const page = (id, archived) => ({
  object: 'page',
  id,
  last_edited_time: '2026-11-01T09:00:00.000Z',
  archived,
  in_trash: archived,
  url: `https://www.notion.so/${id}`,
})

const second = 'cursor-page-2'

/** A page's title, its first heading, which is all Notion's search matches. */
const titleOf = (id) => pages[id][0].heading_1.rich_text[0].plain_text.toLowerCase()

export default {
  'query-database': (input) =>
    input?.start_cursor === second
      ? { object: 'list', results: [page('page-sizes', false)], next_cursor: null, has_more: false }
      : {
          object: 'list',
          results: [page('page-returns', false), page('page-old-returns', true)],
          next_cursor: second,
          has_more: true,
        },
  'search-pages': (input) => ({
    object: 'list',
    results: Object.keys(pages)
      .filter((id) => titleOf(id).includes(String(input?.query ?? '').toLowerCase()))
      .map((id) => page(id, false)),
    next_cursor: null,
    has_more: false,
  }),
  'read-blocks': (input) => ({
    object: 'list',
    type: 'block',
    results: pages[input?.block_id] ?? [],
    next_cursor: null,
    has_more: false,
  }),
}
