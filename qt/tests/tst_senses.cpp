// tst_senses: her face's senses (senses.h): a voice's loudness; where a voice is, from the delay between two channels
#include "../src/senses.h"
#include <QtTest>
#include <random>

class TestSenses : public QObject {
  Q_OBJECT
  // stereo: a voice-like noise (band 300-3500 Hz, roughly: white noise smoothed) reaching the right channel D samples
  // after the left (D < 0: the right first), over a quiet floor; blocks of 2048 frames
  static std::vector<qint16> voice(int d, int blocks, double gain, unsigned seed = 7) {
    std::mt19937 g(seed);
    std::normal_distribution<double> n(0, 1);
    const int len = 2048 * blocks + 64;
    std::vector<double> src(len);
    double a = 0, b = 0;
    for (auto &x : src) { a = 0.6 * a + n(g); b = 0.95 * b + a; x = a - 0.9 * b * 0.1; }
    std::vector<qint16> lr(size_t(2 * 2048 * blocks));
    for (int i = 0; i < 2048 * blocks; ++i) {
      const int il = i + 32, ir = i + 32 - d;
      lr[2 * i] = qint16(std::clamp(gain * src[il] + 30 * n(g), -32767.0, 32767.0));
      lr[2 * i + 1] = qint16(std::clamp(gain * src[ir] + 30 * n(g), -32767.0, 32767.0));
    }
    return lr;
  }
  static double lagOf(int d) {
    Senses::Direction dir;
    const auto quiet = voice(0, 4, 0), loud = voice(d, 8, 2000);
    for (int b = 0; b < 4; ++b) dir.add(quiet.data() + 2 * 2048 * b); // her floor
    for (int b = 0; b < 8; ++b) dir.add(loud.data() + 2 * 2048 * b);
    return dir.lag();
  }
private slots:
  // where: the left first is < 0, the right first > 0, both at once 0; within half a sample. CONTROL: the floor
  // alone tells nothing
  void whereTheVoiceIs() {
    for (int d : {-8, -5, -2, 0, 3, 7}) {
      const double l = lagOf(d);
      QVERIFY2(std::abs(l + d) < 0.5, qPrintable(QString("delay %1: lag %2").arg(d).arg(l))); // d > 0: the left first, < 0
    }
    Senses::Direction dir;
    const auto quiet = voice(0, 6, 0);
    int told = 0;
    for (int b = 0; b < 6; ++b) told += dir.add(quiet.data() + 2 * 2048 * b);
    QCOMPARE(told, 0); // CONTROL
    QVERIFY(!dir.known());
  }
  // level: silence 0, a full-scale sine 1, -30 dBFS about half way
  void loudness() {
    std::vector<qint16> s(320, 0);
    QCOMPARE(Senses::level(s.data(), 320), 0.0);
    for (int i = 0; i < 320; ++i) s[i] = qint16(32000 * std::sin(i * 0.3));
    QCOMPARE(Senses::level(s.data(), 320), 1.0);
    for (int i = 0; i < 320; ++i) s[i] = qint16(32768 * 0.0447 * std::sin(i * 0.3)); // rms -30 dBFS
    QVERIFY(std::abs(Senses::level(s.data(), 320) - 20.0 / 38) < 0.05);
  }
};

QTEST_GUILESS_MAIN(TestSenses)
#include "tst_senses.moc"
