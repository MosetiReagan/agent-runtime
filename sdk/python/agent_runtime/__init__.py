"""Compatibility import for the former Agent Computer Runtime Python client."""

from importlib import import_module
import sys

sys.modules[__name__] = import_module("runstead")
