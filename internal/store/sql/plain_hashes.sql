SELECT id, payload_hash FROM jobs WHERE payload_hash <> '' AND instr(payload_hash, ':') = 0
