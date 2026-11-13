# Searching a set

An agent asks a set a question: `.search(Policies).for(question)`. The answer is a few whole passages, at most 2 KB by default, each with its source, its data class and a mark that the text is untrusted.

Search works by words with no key. When the set names an embedding model and the store can keep vectors, it searches by meaning as well. A set marked personal searches by words only unless its class declares the override.

A set may name a model list to shape its passages (`modelShaping`). The shaping call is a model call like any other: budgeted and metered by the guard.
