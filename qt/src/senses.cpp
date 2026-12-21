// senses.cpp: her voice's loudness and the speaker's direction, from parec (senses.h)
#include "senses.h"
#include <QStandardPaths>
#include <algorithm>
#include <cmath>

Senses::Senses(QObject *parent) : QObject(parent), dir_(2048, 16) {
  for (QProcess *p : {&out_, &in_}) p->setProcessChannelMode(QProcess::ForwardedErrorChannel);
  connect(&out_, &QProcess::readyReadStandardOutput, this, [this] {
    outBuf_ += out_.readAllStandardOutput();
    const int n = 320 * 2; // 20 ms at 16 kHz, one channel
    while (outBuf_.size() >= n) {
      emit voice(level(reinterpret_cast<const qint16 *>(outBuf_.constData()), 320));
      outBuf_.remove(0, n);
    }
  });
  connect(&in_, &QProcess::readyReadStandardOutput, this, [this] {
    inBuf_ += in_.readAllStandardOutput();
    const int n = 2048 * 4; // 2048 frames, two channels
    while (inBuf_.size() >= n) {
      if (dir_.add(reinterpret_cast<const qint16 *>(inBuf_.constData())))
        emit heard(std::clamp(dir_.lag() / sideLag_, -1.0, 1.0));
      inBuf_.remove(0, n);
    }
  });
}

Senses::~Senses() { stop(out_); stop(in_); }

bool Senses::available() { return !QStandardPaths::findExecutable("parec").isEmpty(); }

void Senses::start(QProcess &p, const QStringList &args) {
  if (p.state() != QProcess::NotRunning || !available()) return;
  p.start("parec", args + QStringList{"--format=s16le", "--raw", "--latency-msec=20"});
}

void Senses::stop(QProcess &p) {
  if (p.state() == QProcess::NotRunning) return;
  p.kill();
  p.waitForFinished(500);
}

void Senses::speaking(bool on) {
  if (on) start(out_, {"--device=@DEFAULT_MONITOR@", "--rate=16000", "--channels=1"});
  else { stop(out_); outBuf_.clear(); emit voice(0); }
}

void Senses::listening(bool on) {
  if (on) { dir_.reset(); start(in_, {"--device=" + (mic_.isEmpty() ? QString("@DEFAULT_SOURCE@") : mic_), "--rate=48000", "--channels=2"}); }
  else { stop(in_); inBuf_.clear(); }
}

double Senses::level(const qint16 *s, int n) {
  if (n <= 0) return 0;
  double e = 0;
  for (int i = 0; i < n; ++i) e += double(s[i]) * s[i];
  const double db = 10 * std::log10(e / n / (32768.0 * 32768.0) + 1e-12);
  return std::clamp((db + 50) / 38, 0.0, 1.0);
}

void Senses::fft(std::vector<std::complex<double>> &a, bool inverse) {
  const size_t n = a.size();
  for (size_t i = 1, j = 0; i < n; ++i) {
    size_t bit = n >> 1;
    for (; j & bit; bit >>= 1) j ^= bit;
    j ^= bit;
    if (i < j) std::swap(a[i], a[j]);
  }
  for (size_t len = 2; len <= n; len <<= 1) {
    const double ang = 2 * M_PI / double(len) * (inverse ? 1 : -1);
    const std::complex<double> wl(std::cos(ang), std::sin(ang));
    for (size_t i = 0; i < n; i += len) {
      std::complex<double> w(1);
      for (size_t k = 0; k < len / 2; ++k) {
        const std::complex<double> u = a[i + k], v = a[i + k + len / 2] * w;
        a[i + k] = u + v; a[i + k + len / 2] = u - v; w *= wl;
      }
    }
  }
  if (inverse) for (auto &x : a) x /= double(n);
}

Senses::Direction::Direction(int block, int maxLag) : n_(block), maxLag_(maxLag), sum_(size_t(2 * block)) {}

void Senses::Direction::reset() { blocks_ = 0; std::fill(sum_.begin(), sum_.end(), std::complex<double>()); }

bool Senses::Direction::add(const qint16 *lr) {
  const size_t m = size_t(2 * n_);
  std::vector<std::complex<double>> l(m), r(m);
  double e = 0;
  for (int i = 0; i < n_; ++i) {
    const double w = 0.5 - 0.5 * std::cos(2 * M_PI * i / (n_ - 1)); // Hann
    l[i] = lr[2 * i] * w; r[i] = lr[2 * i + 1] * w;
    e += double(lr[2 * i]) * lr[2 * i] + double(lr[2 * i + 1]) * lr[2 * i + 1];
  }
  e /= 2 * n_;
  // the floor: the quietest blocks' energy, rising slowly; a voice is 3x over it (about 5 dB)
  floor_ = floor_ < 0 ? e : std::min(e, floor_ * 1.02 + 1);
  if (e < 3 * floor_ || e < 2500) return false;
  fft(l, false); fft(r, false);
  // the voice's band only (300-3500 Hz at 48 kHz), whitened: each frequency's phase alone
  const size_t lo = size_t(300.0 * m / 48000), hi = size_t(3500.0 * m / 48000);
  for (auto &x : sum_) x *= 0.7; // the older blocks fade
  for (size_t k = lo; k <= hi; ++k) {
    const std::complex<double> g = l[k] * std::conj(r[k]);
    const double a = std::abs(g);
    if (a > 1e-9) { sum_[k] += g / a; sum_[m - k] += std::conj(g / a); }
  }
  ++blocks_;
  return true;
}

double Senses::Direction::lag() const {
  if (!blocks_) return 0;
  std::vector<std::complex<double>> c = sum_;
  fft(c, true);
  const int m = int(c.size());
  auto at = [&](int t) { return c[size_t((t + m) % m)].real(); };
  int best = 0;
  for (int t = -maxLag_; t <= maxLag_; ++t) if (at(t) > at(best)) best = t;
  // the peak between samples: a parabola through it and its neighbours
  const double y0 = at(best - 1), y1 = at(best), y2 = at(best + 1), d = y0 - 2 * y1 + y2;
  return best + (std::abs(d) > 1e-12 ? 0.5 * (y0 - y2) / d : 0);
}
