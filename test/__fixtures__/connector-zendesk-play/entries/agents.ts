import { entry } from 'baori'

import Comment from '../app/support/agents/comment/Comment.js'

entry.http('/comment', Comment)
