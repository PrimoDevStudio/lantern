import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:multicast_dns/multicast_dns.dart';

class FoundServer {
  FoundServer(this.name, this.host, this.port);
  final String name;
  final String host;
  final int port;
  String get url => 'http://$host:$port';
}

/// Looks for Lantern servers announcing `_lantern._tcp` on the local network.
Future<List<FoundServer>> discover({Duration timeout = const Duration(seconds: 4)}) async {
  if (kIsWeb) return [];
  final client = MDnsClient();
  final found = <String, FoundServer>{};
  try {
    await client.start();
    await for (final ptr
        in client.lookup<PtrResourceRecord>(ResourceRecordQuery.serverPointer('_lantern._tcp.local')).timeout(timeout, onTimeout: (sink) => sink.close())) {
      await for (final srv in client.lookup<SrvResourceRecord>(ResourceRecordQuery.service(ptr.domainName))) {
        await for (final ip in client.lookup<IPAddressResourceRecord>(ResourceRecordQuery.addressIPv4(srv.target))) {
          final name = ptr.domainName.split('._lantern').first;
          found['${ip.address.address}:${srv.port}'] = FoundServer(name, ip.address.address, srv.port);
        }
      }
    }
  } catch (_) {
    // Multicast is blocked on some networks; manual entry still works.
  } finally {
    client.stop();
  }
  return found.values.toList();
}
