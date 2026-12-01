%global _build_id_links none
%global __brp_strip /bin/true
%global __brp_strip_static_archive /bin/true
%global __brp_strip_comment_note /bin/true
%global use_source_date_epoch_as_buildtime 1
%global clamp_mtime_to_source_date_epoch 1

Name: runstead
Version: %{runtime_version}
Release: %{runtime_release}
Provides: agent-runtime = %{version}-%{release}
Obsoletes: agent-runtime < %{version}-%{release}
Summary: Runstead experimental Firecracker microVM runtime
License: Apache-2.0
Source0: runstead-files.tar.gz
ExclusiveArch: x86_64
Requires: systemd
Recommends: iproute, nftables, conntrack-tools
Suggests: postgresql-client

%description
Local runtime, host and guest agents, and optional PostgreSQL control plane.
The operator supplies Firecracker, Jailer, a compatible kernel and a trusted image.

%install
mkdir -p %{buildroot}
tar -xzf %{SOURCE0} -C %{buildroot}

%files
%{_bindir}/runstead
%{_bindir}/agent-runtime
/usr/lib/agent-runtime
/usr/lib/systemd/system/agent-runtime-host.service
/usr/lib/systemd/system/agent-runtime-api.service
/usr/lib/systemd/system/agent-runtime-control-plane.service
/usr/lib/sysusers.d/agent-runtime.conf
%{_docdir}/agent-runtime
