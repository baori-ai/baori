# GitHub: business

An agent reads issues and pull requests, searches them, adds a comment and opens an issue, only in the repositories its connection lists, on one sign-in for the installation. Every comment and every new issue waits for a person to approve it as bound, and text inside an issue never skips that approval. GitHub events reach an agent through a signed webhook: a ping is answered, an event for another repository is dropped, and a redelivery starts no second run.

What it does not do: merge, change repository settings or hooks, delete anything, or reach a repository the connection does not list.
