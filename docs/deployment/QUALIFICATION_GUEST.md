# Build a qualification guest

The qualification guest is a test image for Runstead's dedicated-host regression workflow. It is not a general-purpose production image. Its pinned inputs, test publisher key, and test configuration must not be treated as a production trust root.

The builder requires Linux amd64 and the image-building dependencies documented by its help output. Provide a Runstead Linux amd64 runtime archive, a protected download cache, and a fresh output directory:

    python3 scripts/build_qualification_guest.py --help
    python3 scripts/build_qualification_guest.py \
      --runtime-archive /protected/runstead-linux-amd64.tar.gz \
      --cache /protected/qualification-cache \
      --output /protected/qualification-guest \
      --acknowledge-provenance

The builder verifies pinned inputs and writes the test image and its qualification metadata. Review the output and verification results before using it on an authorized test host. Keep generated keys and raw host results outside Git. For production images, build and sign an image under your own publisher process and follow [artifact qualification](ARTIFACT_QUALIFICATION.md).
