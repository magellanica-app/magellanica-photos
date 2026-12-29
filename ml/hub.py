"""Model files from Hugging Face."""


def cached(load, *args, **kwargs):
    """Loads from the cache, and asks Hugging Face only when a file is missing there.

    Asked at every start, it may answer "too many requests" and hold the start up.
    """
    try:
        return load(*args, local_files_only=True, **kwargs)
    except (OSError, ValueError):
        return load(*args, **kwargs)
