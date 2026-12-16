"""The schema library of Home Assistant.

Home Assistant 2026 uses probatio, which has the API of voluptuous.
"""

try:
    import probatio as vol
except ImportError:  # pragma: no cover
    import voluptuous as vol

__all__ = ["vol"]
