# Webhook registration: why

A subscription in `entries/` that the vendor was never told about starts nothing and says nothing. Where the vendor's API lets the connection's own credential register the webhook, `baori connect` does it and `baori doctor` checks it stays right; where it does not, doctor prints the exact address and events to paste, so nothing is guessed. A vendor that rotates the webhook's signing secret no longer refuses its own deliveries during the switch: the old secret stays taken while `<KEY>_PREVIOUS` is set, and doctor warns until it is unset.
