"""Identify the logical CPU selected for a Linux benchmark."""


def cpu_model(cpuinfo, cpu):
    for record in cpuinfo.split("\n\n"):
        fields = {}
        for line in record.splitlines():
            key, sep, value = line.partition(":")
            if sep:
                fields[key.strip()] = value.strip()
        if fields.get("processor") == str(cpu):
            if fields.get("model name"):
                return fields["model name"]
            return ", ".join(f"{key} {fields[key]}" for key in (
                "CPU implementer", "CPU architecture", "CPU variant", "CPU part", "CPU revision"
            ) if key in fields)
    return ""
