#!/usr/bin/perl
# Scratch by-hand judge (not committed): applies a ledger row's mutant,
# runs its killers on the Go route (bin/ergo test), restores the file.
use strict; use warnings; use JSON::PP;
my ($ledger, $name, $pkg, @killers) = @ARGV;
open(my $lf, '<:raw', $ledger) or die; local $/; my $j = decode_json(<$lf>); close $lf;
my ($row) = grep { $_->{name} eq $name } @{$j->{mutants}};
die "no row $name" unless $row;
my $file = $row->{file};
open(my $f, '<:raw', $file) or die; my $orig = <$f>; close $f;
my $from = $row->{from}; my $to = $row->{to};
utf8::encode($from); utf8::encode($to);
my $at = index($orig, $from);
die "from not found for $name" if $at < 0;
my $mut = substr($orig, 0, $at) . $to . substr($orig, $at + length($from));
open(my $w, '>:raw', $file) or die; print $w $mut; close $w;
my $k = join('|', @killers);
my $out = `cd compiler && ../bin/ergo test --fresh -j 2 $pkg -k '^($k)\$' 2>&1`;
my $rc = $? >> 8;
open($w, '>:raw', $file) or die; print $w $orig; close $w;
my @lines = grep { /FAIL|ok law|ok test|error|PASS/ } split /\n/, $out;
print "JUDGE $name: exit $rc (" . ($rc != 0 ? "killed" : "SURVIVED") . ")\n";
print "  $_\n" for @lines[0 .. ($#lines < 5 ? $#lines : 5)];
